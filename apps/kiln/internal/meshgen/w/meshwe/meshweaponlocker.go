package meshwe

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
	mwplkDefaultStyle  = "military"
	mwplkDefaultWidth  = 1.20
	mwplkDefaultDepth  = 0.62
	mwplkDefaultHeight = 2.05
	mwplkDefaultOpen   = 0.65
	mwplkDefaultLit    = true
	mwplkDefaultSeed   = int64(1)

	mwplkMinWidth  = 0.60
	mwplkMaxWidth  = 3.00
	mwplkMinDepth  = 0.38
	mwplkMaxDepth  = 1.60
	mwplkMinHeight = 1.20
	mwplkMaxHeight = 3.20
	mwplkMinOpen   = 0.0
	mwplkMaxOpen   = 1.0
)

var MeshweaponlockerCommand = &clikit.Command{
	Name:    "meshweaponlocker",
	Summary: "Generate procedural tactical, sci-fi, and police armory weapon locker GLBs (military, scifi, police)",
	Define:  mwplkDefine,
}

type mwplkOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Lit    bool
	Seed   int64
}

type mwplkReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        float64    `json:"open"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	WeaponCount int        `json:"weaponCount"`
	Materials   []string   `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mwplkResult struct {
	clikit.Result
	mwplkReport
}

func mwplkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		openAmt float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mwplkDefaultStyle, "weapon locker `style`: military, scifi, or police")
	fs.Float64Var(&width, "width", mwplkDefaultWidth, "cabinet `width` in meters (0.60..3.00)")
	fs.Float64Var(&depth, "depth", mwplkDefaultDepth, "cabinet `depth` in meters (0.38..1.60)")
	fs.Float64Var(&height, "height", mwplkDefaultHeight, "cabinet `height` in meters (1.20..3.20)")
	fs.Float64Var(&openAmt, "open", mwplkDefaultOpen, "hinged double door `opening` fraction (0.0 closed .. 1.0 wide open)")
	fs.BoolVar(&lit, "lit", mwplkDefaultLit, "enable glowing internal rack LEDs and keypad status indicators")
	fs.Int64Var(&seed, "seed", mwplkDefaultSeed, "deterministic PRNG `seed` for weapon and gear micro-variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh weaponlocker takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh weaponlocker needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mwplkValidStyle(style) {
			return clikit.Usagef("-style must be military, scifi, or police, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mwplkMinWidth || width > mwplkMaxWidth {
			return clikit.Usagef("-width must be in [%.2f, %.2f], got %v", mwplkMinWidth, mwplkMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mwplkMinDepth || depth > mwplkMaxDepth {
			return clikit.Usagef("-depth must be in [%.2f, %.2f], got %v", mwplkMinDepth, mwplkMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mwplkMinHeight || height > mwplkMaxHeight {
			return clikit.Usagef("-height must be in [%.2f, %.2f], got %v", mwplkMinHeight, mwplkMaxHeight, height)
		}
		if math.IsNaN(openAmt) || math.IsInf(openAmt, 0) || openAmt < mwplkMinOpen || openAmt > mwplkMaxOpen {
			return clikit.Usagef("-open must be in [%.1f, %.1f], got %v", mwplkMinOpen, mwplkMaxOpen, openAmt)
		}

		opts := mwplkOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   openAmt,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mwplkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwplkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshweaponlocker"},
			mwplkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, open=%.2f, lit=%t, weapons=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.WeaponCount, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwplkValidStyle(style string) bool {
	switch style {
	case "military", "scifi", "police":
		return true
	default:
		return false
	}
}

// ============================================================================
// Deterministic PRNG & Math Helpers
// ============================================================================

type mwplkRNG struct {
	state uint64
}

func mwplkNewRNG(seed int64) *mwplkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwplkRNG{state: s}
}

func (r *mwplkRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwplkRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mwplkRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mwplkYawFrame struct {
	ox, oy, oz float64
	cosY, sinY float64
}

func mwplkNewYawFrame(ox, oy, oz, yaw float64) mwplkYawFrame {
	return mwplkYawFrame{
		ox:   ox,
		oy:   oy,
		oz:   oz,
		cosY: math.Cos(yaw),
		sinY: math.Sin(yaw),
	}
}

func (f mwplkYawFrame) point(lx, ly, lz float64) (float64, float64, float64) {
	return f.ox + lx*f.cosY + lz*f.sinY,
		f.oy + ly,
		f.oz - lx*f.sinY + lz*f.cosY
}

func (f mwplkYawFrame) dir(lx, ly, lz float64) (float64, float64, float64) {
	return lx*f.cosY + lz*f.sinY,
		ly,
		-lx*f.sinY + lz*f.cosY
}

func mwplkNormalize(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{
		X: float32(x / l),
		Y: float32(y / l),
		Z: float32(z / l),
	}
}

func mwplkRotateEuler(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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

func mwplkCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

// ============================================================================
// Submesh & Builder
// ============================================================================

type mwplkMatDef struct {
	name        string
	color       [4]float32
	roughness   float32
	metallic    float32
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type mwplkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mwplkSubmesh) addVertex(pos, nrm math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, pos)
	s.normals = append(s.normals, nrm)
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mwplkSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *mwplkSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

type mwplkBuilder struct {
	body      *mwplkSubmesh
	trim      *mwplkSubmesh
	chrome    *mwplkSubmesh
	gunMetal  *mwplkSubmesh
	polymer   *mwplkSubmesh
	gear      *mwplkSubmesh
	padding   *mwplkSubmesh
	light     *mwplkSubmesh
	indicator *mwplkSubmesh
	glass     *mwplkSubmesh

	weaponCount int
	rng         *mwplkRNG
}

func mwplkNewBuilder(seed int64) *mwplkBuilder {
	return &mwplkBuilder{
		body:      &mwplkSubmesh{},
		trim:      &mwplkSubmesh{},
		chrome:    &mwplkSubmesh{},
		gunMetal:  &mwplkSubmesh{},
		polymer:   &mwplkSubmesh{},
		gear:      &mwplkSubmesh{},
		padding:   &mwplkSubmesh{},
		light:     &mwplkSubmesh{},
		indicator: &mwplkSubmesh{},
		glass:     &mwplkSubmesh{},
		rng:       mwplkNewRNG(seed),
	}
}

func (b *mwplkBuilder) allSubmeshes() []*mwplkSubmesh {
	return []*mwplkSubmesh{
		b.body, b.trim, b.chrome, b.gunMetal, b.polymer,
		b.gear, b.padding, b.light, b.indicator, b.glass,
	}
}

// ============================================================================
// Geometry Primitives
// ============================================================================

var mwplkBoxFaces = [6]struct {
	n [3]float64
	v [4][3]float64
}{
	// +Z front
	{n: [3]float64{0, 0, 1}, v: [4][3]float64{{-0.5, -0.5, 0.5}, {0.5, -0.5, 0.5}, {0.5, 0.5, 0.5}, {-0.5, 0.5, 0.5}}},
	// -Z back
	{n: [3]float64{0, 0, -1}, v: [4][3]float64{{0.5, -0.5, -0.5}, {-0.5, -0.5, -0.5}, {-0.5, 0.5, -0.5}, {0.5, 0.5, -0.5}}},
	// +X right
	{n: [3]float64{1, 0, 0}, v: [4][3]float64{{0.5, -0.5, 0.5}, {0.5, -0.5, -0.5}, {0.5, 0.5, -0.5}, {0.5, 0.5, 0.5}}},
	// -X left
	{n: [3]float64{-1, 0, 0}, v: [4][3]float64{{-0.5, -0.5, -0.5}, {-0.5, -0.5, 0.5}, {-0.5, 0.5, 0.5}, {-0.5, 0.5, -0.5}}},
	// +Y top
	{n: [3]float64{0, 1, 0}, v: [4][3]float64{{-0.5, 0.5, 0.5}, {0.5, 0.5, 0.5}, {0.5, 0.5, -0.5}, {-0.5, 0.5, -0.5}}},
	// -Y bottom
	{n: [3]float64{0, -1, 0}, v: [4][3]float64{{-0.5, -0.5, -0.5}, {0.5, -0.5, -0.5}, {0.5, -0.5, 0.5}, {-0.5, -0.5, 0.5}}},
}

var mwplkQuadUVs = [4]math3d.Vec2{
	{X: 0, Y: 0},
	{X: 1, Y: 0},
	{X: 1, Y: 1},
	{X: 0, Y: 1},
}

func mwplkAddBox(sm *mwplkSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	for _, f := range mwplkBoxFaces {
		n := math3d.Vec3{X: float32(f.n[0]), Y: float32(f.n[1]), Z: float32(f.n[2])}
		var idx [4]uint32
		for i, c := range f.v {
			p := math3d.Vec3{
				X: float32(cx + c[0]*sx),
				Y: float32(cy + c[1]*sy),
				Z: float32(cz + c[2]*sz),
			}
			idx[i] = sm.addVertex(p, n, mwplkQuadUVs[i])
		}
		sm.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mwplkAddRotBox(sm *mwplkSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	for _, f := range mwplkBoxFaces {
		nx, ny, nz := mwplkRotateEuler(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		n := mwplkNormalize(nx, ny, nz)
		var idx [4]uint32
		for i, c := range f.v {
			px, py, pz := mwplkRotateEuler(c[0]*sx, c[1]*sy, c[2]*sz, rx, ry, rz)
			p := math3d.Vec3{
				X: float32(cx + px),
				Y: float32(cy + py),
				Z: float32(cz + pz),
			}
			idx[i] = sm.addVertex(p, n, mwplkQuadUVs[i])
		}
		sm.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mwplkAddYawBox(sm *mwplkSubmesh, tr mwplkYawFrame, lx, ly, lz, sx, sy, sz float64) {
	mwplkAddYawRotBox(sm, tr, lx, ly, lz, sx, sy, sz, 0, 0, 0)
}

func mwplkAddYawRotBox(sm *mwplkSubmesh, tr mwplkYawFrame, lx, ly, lz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	for _, f := range mwplkBoxFaces {
		nx, ny, nz := mwplkRotateEuler(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		wx, wy, wz := tr.dir(nx, ny, nz)
		n := mwplkNormalize(wx, wy, wz)
		var idx [4]uint32
		for i, c := range f.v {
			px, py, pz := mwplkRotateEuler(c[0]*sx, c[1]*sy, c[2]*sz, rx, ry, rz)
			gx, gy, gz := tr.point(lx+px, ly+py, lz+pz)
			p := math3d.Vec3{X: float32(gx), Y: float32(gy), Z: float32(gz)}
			idx[i] = sm.addVertex(p, n, mwplkQuadUVs[i])
		}
		sm.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mwplkAddCylinder(sm *mwplkSubmesh, x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Construct orthonormal tangent basis (u, v) perpendicular to axis a.
	var refX, refY, refZ float64
	if math.Abs(ay) < 0.9 {
		refY = 1
	} else {
		refX = 1
	}
	ux := ay*refZ - az*refY
	uy := az*refX - ax*refZ
	uz := ax*refY - ay*refX
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/ul, uy/ul, uz/ul

	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	slope := (r0 - r1) / length

	// Side wall.
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		uCoord := float64(i) / float64(segs)
		ang := uCoord * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ca*ux + sa*vx
		ry := ca*uy + sa*vy
		rz := ca*uz + sa*vz
		n := mwplkNormalize(rx+ax*slope, ry+ay*slope, rz+az*slope)

		p0 := math3d.Vec3{
			X: float32(x0 + rx*r0),
			Y: float32(y0 + ry*r0),
			Z: float32(z0 + rz*r0),
		}
		p1 := math3d.Vec3{
			X: float32(x1 + rx*r1),
			Y: float32(y1 + ry*r1),
			Z: float32(z1 + rz*r1),
		}
		ring0[i] = sm.addVertex(p0, n, math3d.Vec2{X: float32(uCoord), Y: 0})
		ring1[i] = sm.addVertex(p1, n, math3d.Vec2{X: float32(uCoord), Y: 1})
	}
	for i := 0; i < segs; i++ {
		sm.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mwplkNormalize(-ax, -ay, -az)
		cIdx := sm.addVertex(math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(z0)}, n0, math3d.Vec2{X: 0.5, Y: 0.5})
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ca*ux + sa*vx
			ry := ca*uy + sa*vy
			rz := ca*uz + sa*vz
			p := math3d.Vec3{X: float32(x0 + rx*r0), Y: float32(y0 + ry*r0), Z: float32(z0 + rz*r0)}
			rim[i] = sm.addVertex(p, n0, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sm.addTri(cIdx, rim[next], rim[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := mwplkNormalize(ax, ay, az)
		cIdx := sm.addVertex(math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(z1)}, n1, math3d.Vec2{X: 0.5, Y: 0.5})
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ca*ux + sa*vx
			ry := ca*uy + sa*vy
			rz := ca*uz + sa*vz
			p := math3d.Vec3{X: float32(x1 + rx*r1), Y: float32(y1 + ry*r1), Z: float32(z1 + rz*r1)}
			rim[i] = sm.addVertex(p, n1, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sm.addTri(cIdx, rim[i], rim[next])
		}
	}
}

func mwplkAddYawCylinder(sm *mwplkSubmesh, tr mwplkYawFrame, lx0, ly0, lz0, lx1, ly1, lz1, r0, r1 float64, segs int, cap0, cap1 bool) {
	x0, y0, z0 := tr.point(lx0, ly0, lz0)
	x1, y1, z1 := tr.point(lx1, ly1, lz1)
	mwplkAddCylinder(sm, x0, y0, z0, x1, y1, z1, r0, r1, segs, cap0, cap1)
}

// mwplkAddYawTorusZ adds a torus centered at (lx, ly, lz) in tr's local frame, lying in the local XY plane (axis along local +Z).
func mwplkAddYawTorusZ(sm *mwplkSubmesh, tr mwplkYawFrame, lx, ly, lz, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majSegs < 6 || minSegs < 4 {
		return
	}
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := lx + r*ct
			py := ly + r*st
			pz := lz + minorR*sp
			nx := cp * ct
			ny := cp * st
			nz := sp
			gx, gy, gz := tr.point(px, py, pz)
			wnx, wny, wnz := tr.dir(nx, ny, nz)
			grid[i][j] = sm.addVertex(
				math3d.Vec3{X: float32(gx), Y: float32(gy), Z: float32(gz)},
				mwplkNormalize(wnx, wny, wnz),
				math3d.Vec2{X: float32(u), Y: float32(v)},
			)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			sm.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// mwplkAddHelmetDome builds a domed hemisphere (upper half) with flat bottom cap.
func mwplkAddHelmetDome(sm *mwplkSubmesh, cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 3 {
		rings = 3
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		elev := v * (math.Pi * 0.5)
		ce, se := math.Cos(elev), math.Sin(elev)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			az := u * 2 * math.Pi
			ca, sa := math.Cos(az), math.Sin(az)
			px := cx + rx*ce*ca
			py := cy + ry*se
			pz := cz + rz*ce*sa
			n := mwplkNormalize(ce*ca/rx, se/ry, ce*sa/rz)
			grid[r][s] = sm.addVertex(
				math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)},
				n,
				math3d.Vec2{X: float32(u), Y: float32(v)},
			)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			sm.addQuad(grid[r][s], grid[r+1][s], grid[r+1][s+1], grid[r][s+1])
		}
	}
	// Bottom cap.
	nBot := math3d.Vec3{X: 0, Y: -1, Z: 0}
	cIdx := sm.addVertex(math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)}, nBot, math3d.Vec2{X: 0.5, Y: 0.5})
	rim := make([]uint32, segs)
	for s := 0; s < segs; s++ {
		az := float64(s) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(az), math.Sin(az)
		rim[s] = sm.addVertex(
			math3d.Vec3{X: float32(cx + rx*ca), Y: float32(cy), Z: float32(cz + rz*sa)},
			nBot,
			math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)},
		)
	}
	for s := 0; s < segs; s++ {
		next := (s + 1) % segs
		sm.addTri(cIdx, rim[s], rim[next])
	}
}

// ============================================================================
// Materials
// ============================================================================

func mwplkMaterials(style string, lit bool) (body, trim, chrome, gunMetal, polymer, gear, padding, light, indicator, glass mwplkMatDef) {
	gunMetal = mwplkMatDef{
		name:      "weapon_gunmetal",
		color:     [4]float32{0.13, 0.14, 0.16, 1},
		roughness: 0.34,
		metallic:  0.86,
	}
	padding = mwplkMatDef{
		name:      "rack_rubber_padding",
		color:     [4]float32{0.10, 0.10, 0.11, 1},
		roughness: 0.84,
		metallic:  0.02,
	}
	glass = mwplkMatDef{
		name:        "armored_viewport_glass",
		color:       [4]float32{0.30, 0.72, 0.88, 0.32},
		roughness:   0.08,
		metallic:    0.05,
		alphaMode:   render3d.AlphaBlend,
		doubleSided: true,
	}

	switch style {
	case "scifi":
		body = mwplkMatDef{
			name:      "scifi_dark_titanium",
			color:     [4]float32{0.14, 0.16, 0.20, 1},
			roughness: 0.36,
			metallic:  0.80,
		}
		trim = mwplkMatDef{
			name:      "scifi_ceramic_white",
			color:     [4]float32{0.83, 0.86, 0.90, 1},
			roughness: 0.30,
			metallic:  0.16,
		}
		chrome = mwplkMatDef{
			name:      "scifi_anodized_alloy",
			color:     [4]float32{0.64, 0.70, 0.76, 1},
			roughness: 0.24,
			metallic:  0.90,
		}
		polymer = mwplkMatDef{
			name:      "scifi_composite_grip",
			color:     [4]float32{0.18, 0.20, 0.24, 1},
			roughness: 0.44,
			metallic:  0.22,
		}
		gear = mwplkMatDef{
			name:      "scifi_cell_casing",
			color:     [4]float32{0.26, 0.31, 0.38, 1},
			roughness: 0.32,
			metallic:  0.72,
		}
		if lit {
			light = mwplkMatDef{
				name:      "scifi_cyan_led_strip",
				color:     [4]float32{0.22, 0.92, 1.0, 1},
				roughness: 0.15,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 0.50, Y: 2.55, Z: 3.10},
			}
			indicator = mwplkMatDef{
				name:      "scifi_biometric_glow",
				color:     [4]float32{0.18, 0.96, 0.86, 1},
				roughness: 0.18,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 0.35, Y: 2.40, Z: 2.10},
			}
		} else {
			light = mwplkMatDef{
				name:      "scifi_led_strip_off",
				color:     [4]float32{0.15, 0.20, 0.23, 1},
				roughness: 0.22,
				metallic:  0.10,
			}
			indicator = mwplkMatDef{
				name:      "scifi_biometric_off",
				color:     [4]float32{0.12, 0.15, 0.17, 1},
				roughness: 0.24,
				metallic:  0.10,
			}
		}

	case "police":
		body = mwplkMatDef{
			name:      "police_matte_navy_steel",
			color:     [4]float32{0.10, 0.15, 0.25, 1},
			roughness: 0.46,
			metallic:  0.56,
		}
		trim = mwplkMatDef{
			name:      "police_vault_charcoal",
			color:     [4]float32{0.16, 0.18, 0.21, 1},
			roughness: 0.44,
			metallic:  0.68,
		}
		chrome = mwplkMatDef{
			name:      "police_vault_chrome",
			color:     [4]float32{0.82, 0.85, 0.89, 1},
			roughness: 0.16,
			metallic:  0.96,
		}
		polymer = mwplkMatDef{
			name:      "police_tactical_polymer",
			color:     [4]float32{0.12, 0.12, 0.13, 1},
			roughness: 0.62,
			metallic:  0.06,
		}
		gear = mwplkMatDef{
			name:      "police_brass_badge_trim",
			color:     [4]float32{0.76, 0.60, 0.22, 1},
			roughness: 0.28,
			metallic:  0.88,
		}
		if lit {
			light = mwplkMatDef{
				name:      "police_vault_led_strip",
				color:     [4]float32{0.90, 0.95, 1.0, 1},
				roughness: 0.18,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 2.00, Y: 2.20, Z: 2.45},
			}
			indicator = mwplkMatDef{
				name:      "police_keypad_armed_led",
				color:     [4]float32{0.24, 0.68, 1.0, 1},
				roughness: 0.18,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 0.30, Y: 1.45, Z: 2.75},
			}
		} else {
			light = mwplkMatDef{
				name:      "police_vault_led_off",
				color:     [4]float32{0.18, 0.20, 0.22, 1},
				roughness: 0.24,
				metallic:  0.10,
			}
			indicator = mwplkMatDef{
				name:      "police_keypad_led_off",
				color:     [4]float32{0.12, 0.14, 0.16, 1},
				roughness: 0.25,
				metallic:  0.10,
			}
		}

	default: // military
		body = mwplkMatDef{
			name:      "military_olive_drab_steel",
			color:     [4]float32{0.23, 0.27, 0.19, 1},
			roughness: 0.56,
			metallic:  0.42,
		}
		trim = mwplkMatDef{
			name:      "military_dark_steel_mesh",
			color:     [4]float32{0.16, 0.17, 0.17, 1},
			roughness: 0.48,
			metallic:  0.74,
		}
		chrome = mwplkMatDef{
			name:      "military_brushed_steel",
			color:     [4]float32{0.48, 0.50, 0.49, 1},
			roughness: 0.34,
			metallic:  0.86,
		}
		polymer = mwplkMatDef{
			name:      "military_tactical_polymer",
			color:     [4]float32{0.16, 0.16, 0.15, 1},
			roughness: 0.68,
			metallic:  0.08,
		}
		gear = mwplkMatDef{
			name:      "military_ammo_can_olive",
			color:     [4]float32{0.28, 0.34, 0.20, 1},
			roughness: 0.54,
			metallic:  0.30,
		}
		if lit {
			light = mwplkMatDef{
				name:      "military_rack_led_strip",
				color:     [4]float32{0.96, 0.97, 0.90, 1},
				roughness: 0.18,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 2.15, Y: 2.25, Z: 1.85},
			}
			indicator = mwplkMatDef{
				name:      "military_keypad_status_led",
				color:     [4]float32{0.30, 0.95, 0.42, 1},
				roughness: 0.18,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 0.40, Y: 2.35, Z: 0.60},
			}
		} else {
			light = mwplkMatDef{
				name:      "military_rack_led_off",
				color:     [4]float32{0.18, 0.20, 0.18, 1},
				roughness: 0.24,
				metallic:  0.10,
			}
			indicator = mwplkMatDef{
				name:      "military_keypad_led_off",
				color:     [4]float32{0.13, 0.14, 0.13, 1},
				roughness: 0.25,
				metallic:  0.10,
			}
		}
	}
	return
}

// ============================================================================
// Core Build Pipeline
// ============================================================================

func mwplkBuild(opts mwplkOptions) (*scenemodel.Built, mwplkReport, error) {
	if !mwplkValidStyle(opts.Style) {
		return nil, mwplkReport{}, fmt.Errorf("gen mesh weaponlocker: invalid style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < mwplkMinWidth || opts.Width > mwplkMaxWidth {
		return nil, mwplkReport{}, fmt.Errorf("gen mesh weaponlocker: width %v out of range", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < mwplkMinDepth || opts.Depth > mwplkMaxDepth {
		return nil, mwplkReport{}, fmt.Errorf("gen mesh weaponlocker: depth %v out of range", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < mwplkMinHeight || opts.Height > mwplkMaxHeight {
		return nil, mwplkReport{}, fmt.Errorf("gen mesh weaponlocker: height %v out of range", opts.Height)
	}
	if math.IsNaN(opts.Open) || math.IsInf(opts.Open, 0) || opts.Open < mwplkMinOpen || opts.Open > mwplkMaxOpen {
		return nil, mwplkReport{}, fmt.Errorf("gen mesh weaponlocker: open %v out of range", opts.Open)
	}

	b := mwplkNewBuilder(opts.Seed)
	mwplkBuildCabinet(b, opts)

	// Ground strictly on y = 0.
	minY := math.Inf(1)
	for _, sm := range b.allSubmeshes() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mwplkReport{}, errors.New("gen mesh weaponlocker: generated empty geometry")
	}

	yShift := float32(minY)
	for _, sm := range b.allSubmeshes() {
		for i := range sm.positions {
			sm.positions[i].Y -= yShift
		}
	}

	mBody, mTrim, mChrome, mGun, mPoly, mGear, mPad, mLight, mInd, mGlass := mwplkMaterials(opts.Style, opts.Lit)

	specs := []struct {
		sub *mwplkSubmesh
		mat mwplkMatDef
	}{
		{b.body, mBody},
		{b.trim, mTrim},
		{b.chrome, mChrome},
		{b.gunMetal, mGun},
		{b.polymer, mPoly},
		{b.gear, mGear},
		{b.padding, mPad},
		{b.light, mLight},
		{b.indicator, mInd},
		{b.glass, mGlass},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 || len(sp.sub.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		matNames = append(matNames, sp.mat.name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.WithArea(sp.sub.positions, sp.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name: sp.mat.name,
				BaseColor: math3d.Vec4{
					X: sp.mat.color[0],
					Y: sp.mat.color[1],
					Z: sp.mat.color[2],
					W: sp.mat.color[3],
				},
				Roughness:   sp.mat.roughness,
				Metallic:    sp.mat.metallic,
				Emissive:    sp.mat.emissive,
				AlphaMode:   sp.mat.alphaMode,
				DoubleSided: sp.mat.doubleSided,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("weaponlocker")
	if err := root.AddChild(node); err != nil {
		return nil, mwplkReport{}, fmt.Errorf("gen mesh weaponlocker: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"weaponlocker": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "weaponlocker",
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

	rep := mwplkReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Open:        opts.Open,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		WeaponCount: b.weaponCount,
		Materials:   matNames,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mwplkCleanVec3(bMin),
		BoundsMax:   mwplkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwplkWriteGLB(outPath string, opts mwplkOptions) (mwplkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwplkReport{}, errors.New("gen mesh weaponlocker: output path is required")
	}
	built, rep, err := mwplkBuild(opts)
	if err != nil {
		return mwplkReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwplkReport{}, fmt.Errorf("gen mesh weaponlocker: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwplkReport{}, fmt.Errorf("gen mesh weaponlocker: mkdir: %w", err)
	}
	if err := mwplkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwplkReport{}, fmt.Errorf("gen mesh weaponlocker: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mwplkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshweaponlocker-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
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

// ============================================================================
// Cabinet Layout & Style Builders
// ============================================================================

type mwplkLayout struct {
	w, d, h     float64
	wallT       float64
	backT       float64
	plinthH     float64
	roofT       float64
	innerW      float64
	innerD      float64
	innerH      float64
	yFloor      float64
	yLowerShelf float64
	yUpperShelf float64
	yCeiling    float64
	zBackInner  float64
	zFrontOuter float64
	doorT       float64
}

func mwplkComputeLayout(opts mwplkOptions) mwplkLayout {
	w, d, h := opts.Width, opts.Depth, opts.Height
	wallT := math.Max(0.032, math.Min(0.065, w*0.04))
	if opts.Style == "police" {
		wallT *= 1.18
	}
	backT := wallT * 0.85
	plinthH := math.Max(0.06, math.Min(0.14, h*0.045))
	roofT := math.Max(0.045, math.Min(0.11, h*0.035))
	doorT := 0.032
	if opts.Style == "police" {
		doorT = 0.048
	} else if opts.Style == "scifi" {
		doorT = 0.040
	}

	innerW := w - 2*wallT
	innerD := d - backT - doorT
	yFloor := plinthH
	yCeiling := h - roofT
	innerH := yCeiling - yFloor

	yLowerShelf := yFloor + innerH*0.24
	yUpperShelf := yFloor + innerH*0.79

	return mwplkLayout{
		w:           w,
		d:           d,
		h:           h,
		wallT:       wallT,
		backT:       backT,
		plinthH:     plinthH,
		roofT:       roofT,
		innerW:      innerW,
		innerD:      innerD,
		innerH:      innerH,
		yFloor:      yFloor,
		yLowerShelf: yLowerShelf,
		yUpperShelf: yUpperShelf,
		yCeiling:    yCeiling,
		zBackInner:  -d*0.5 + backT,
		zFrontOuter: d * 0.5,
		doorT:       doorT,
	}
}

func mwplkBuildCabinet(b *mwplkBuilder, opts mwplkOptions) {
	lay := mwplkComputeLayout(opts)

	// 1. Structural shell, plinth, roof, and style exterior armor.
	mwplkBuildShell(b, lay, opts)

	// 2. Interior shelves, slotted barrel-rest & buttstock racks, lighting strips.
	mwplkBuildInteriorStructure(b, lay, opts)

	// 3. Populate main rifle bay with vertical weapons.
	mwplkBuildWeaponRow(b, lay, opts)

	// 4. Populate lower compartment (ammo shelves, holstered sidearms, or police vault drawer).
	mwplkBuildLowerCompartment(b, lay, opts)

	// 5. Populate upper gear shelf (military ammo cans & helmets, scifi plasma cells, police gear).
	mwplkBuildUpperShelfGear(b, lay, opts)

	// 6. Hinged double doors pivoted outward by opts.Open, plus hardware/locks/keypads.
	mwplkBuildDoors(b, lay, opts)
}

func mwplkBuildShell(b *mwplkBuilder, lay mwplkLayout, opts mwplkOptions) {
	// Recessed steel base plinth + 4 corner leveling pads.
	mwplkAddBox(b.trim, 0, lay.plinthH*0.5, -0.008, lay.w-0.02, lay.plinthH*0.82, lay.d-0.02)
	mwplkAddBox(b.body, 0, lay.yFloor-0.014, 0, lay.w, 0.028, lay.d)
	footH := lay.plinthH * 0.24
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (lay.w*0.5 - 0.05)
			fz := sz * (lay.d*0.5 - 0.05)
			mwplkAddBox(b.padding, fx, footH*0.5, fz, 0.07, footH, 0.07)
		}
	}

	// Left, right, and rear walls.
	sideMidY := lay.yFloor + lay.innerH*0.5
	mwplkAddBox(b.body, -lay.w*0.5+lay.wallT*0.5, sideMidY, 0, lay.wallT, lay.innerH, lay.d)
	mwplkAddBox(b.body, lay.w*0.5-lay.wallT*0.5, sideMidY, 0, lay.wallT, lay.innerH, lay.d)
	mwplkAddBox(b.body, 0, sideMidY, -lay.d*0.5+lay.backT*0.5, lay.innerW+0.004, lay.innerH, lay.backT)

	// Roof slab.
	mwplkAddBox(b.body, 0, lay.yCeiling+lay.roofT*0.5, 0, lay.w, lay.roofT, lay.d)

	// Interior rear reinforcement ribs (vertical steel channels).
	ribCount := 3
	for i := 0; i < ribCount; i++ {
		t := (float64(i) + 0.5) / float64(ribCount)
		rx := -lay.innerW*0.42 + t*lay.innerW*0.84
		mwplkAddBox(b.trim, rx, sideMidY, lay.zBackInner+0.009, 0.032, lay.innerH-0.04, 0.018)
	}

	// Style-specific exterior armor and roof details.
	switch opts.Style {
	case "military":
		// Welded corner bumper guards & steel angle brackets.
		for _, sx := range []float64{-1, 1} {
			cx := sx * (lay.w*0.5 + 0.004)
			for _, py := range []float64{lay.yFloor + 0.08, lay.yFloor + lay.innerH*0.5, lay.yCeiling - 0.08} {
				mwplkAddBox(b.trim, cx, py, lay.zFrontOuter-0.03, 0.014, 0.11, 0.07)
				mwplkAddBox(b.trim, cx, py, -lay.zFrontOuter+0.03, 0.014, 0.11, 0.07)
			}
			// Side carry/tie-down handles.
			hy := lay.yFloor + lay.innerH*0.58
			mwplkAddBox(b.chrome, sx*(lay.w*0.5+0.016), hy, 0, 0.016, 0.022, 0.18)
			mwplkAddBox(b.trim, sx*(lay.w*0.5+0.006), hy, -0.08, 0.016, 0.032, 0.024)
			mwplkAddBox(b.trim, sx*(lay.w*0.5+0.006), hy, 0.08, 0.016, 0.032, 0.024)
		}
		// Top roof tie-down rails and ventilation louver grille.
		mwplkAddBox(b.trim, 0, lay.h+0.012, -0.04, lay.w*0.72, 0.024, lay.d*0.54)
		for i := 0; i < 5; i++ {
			vz := -lay.d*0.20 + float64(i)*(lay.d*0.09)
			mwplkAddRotBox(b.body, 0, lay.h+0.024, vz, lay.w*0.56, 0.010, 0.028, 0.35, 0, 0)
		}

	case "scifi":
		// Chamfered white & dark-titanium side armor pilasters and brow canopy.
		for _, sx := range []float64{-1, 1} {
			// Beveled front armor cheek strips.
			mwplkAddRotBox(b.trim, sx*(lay.w*0.5+0.008), sideMidY, lay.zFrontOuter-0.055, 0.028, lay.innerH*0.92, 0.09, 0, sx*0.22, 0)
			// White upper/lower side armor plates.
			mwplkAddBox(b.trim, sx*(lay.w*0.5+0.010), lay.yFloor+lay.innerH*0.74, -0.02, 0.020, lay.innerH*0.42, lay.d*0.74)
			mwplkAddBox(b.trim, sx*(lay.w*0.5+0.010), lay.yFloor+lay.innerH*0.24, -0.02, 0.020, lay.innerH*0.36, lay.d*0.74)
			// Glowing cyan side accent slits.
			mwplkAddBox(b.light, sx*(lay.w*0.5+0.019), lay.yFloor+lay.innerH*0.50, 0.02, 0.008, lay.innerH*0.14, 0.024)
		}
		// Chamfered overhead brow canopy + front status bar.
		mwplkAddBox(b.trim, 0, lay.h+0.026, 0.025, lay.w*0.92, 0.052, lay.d*0.96)
		mwplkAddRotBox(b.body, 0, lay.h+0.030, lay.zFrontOuter+0.018, lay.w*0.86, 0.044, 0.040, -0.35, 0, 0)
		mwplkAddBox(b.light, 0, lay.h+0.024, lay.zFrontOuter+0.036, lay.w*0.44, 0.014, 0.010)
		// Biometric keypad panel on front-right pilaster (always visible even when doors open).
		px := lay.w*0.5 - lay.wallT*0.45
		py := lay.yFloor + lay.innerH*0.58
		pz := lay.zFrontOuter + 0.012
		mwplkAddBox(b.trim, px, py, pz, 0.046, 0.16, 0.022)
		mwplkAddBox(b.indicator, px, py+0.042, pz+0.011, 0.032, 0.048, 0.006)
		mwplkAddBox(b.chrome, px, py-0.032, pz+0.011, 0.030, 0.056, 0.006)

	case "police":
		// Heavy beveled vault frame molding around the front opening.
		mwplkAddBox(b.trim, 0, lay.h+0.014, 0.006, lay.w+0.024, 0.028, lay.d+0.020)
		mwplkAddBox(b.chrome, 0, lay.yCeiling+lay.roofT*0.5, lay.zFrontOuter+0.006, lay.w*0.64, 0.016, 0.012)
		// Precinct brass nameplate on top center header.
		mwplkAddBox(b.gear, 0, lay.yCeiling+lay.roofT*0.5, lay.zFrontOuter+0.012, 0.22, 0.034, 0.008)
		// Side steel reinforcement bands.
		for _, sx := range []float64{-1, 1} {
			for _, f := range []float64{0.22, 0.54, 0.84} {
				mwplkAddBox(b.trim, sx*(lay.w*0.5+0.005), lay.yFloor+lay.innerH*f, 0, 0.010, 0.048, lay.d-0.04)
			}
		}
	}
}

func mwplkBuildInteriorStructure(b *mwplkBuilder, lay mwplkLayout, opts mwplkOptions) {
	shelfT := 0.024
	shelfD := lay.innerD - 0.02
	shelfZ := lay.zBackInner + shelfD*0.5

	// Lower compartment divider shelf (also rifle buttstock deck).
	mwplkAddBox(b.trim, 0, lay.yLowerShelf, shelfZ, lay.innerW-0.004, shelfT, shelfD)
	// Rubberized buttstock mat on top of the lower shelf.
	mwplkAddBox(b.padding, 0, lay.yLowerShelf+shelfT*0.5+0.007, lay.zBackInner+lay.innerD*0.42, lay.innerW-0.03, 0.014, lay.innerD*0.72)

	// Upper gear shelf above the rifles.
	mwplkAddBox(b.trim, 0, lay.yUpperShelf, shelfZ, lay.innerW-0.004, shelfT, shelfD)

	// Slotted rubberized barrel-rest rail at ~68% up the rifle bay.
	bayH := lay.yUpperShelf - lay.yLowerShelf
	restY := lay.yLowerShelf + bayH*0.68
	restZ := lay.zBackInner + lay.innerD*0.24
	mwplkAddBox(b.trim, 0, restY, restZ-0.025, lay.innerW-0.01, 0.032, 0.055)
	mwplkAddBox(b.padding, 0, restY, restZ+0.012, lay.innerW-0.02, 0.026, 0.026)

	// Interior rack LED lighting strips (left/right vertical jambs + overhead under-shelf bar).
	ledZ := lay.zFrontOuter - lay.doorT - 0.035
	ledH := bayH * 0.84
	ledY := lay.yLowerShelf + bayH*0.5
	for _, sx := range []float64{-1, 1} {
		lx := sx * (lay.innerW*0.5 - 0.012)
		mwplkAddBox(b.trim, lx, ledY, ledZ, 0.018, ledH+0.02, 0.022)
		mwplkAddBox(b.light, lx-sx*0.009, ledY, ledZ+0.004, 0.007, ledH, 0.012)
	}
	// Overhead light bar under the upper shelf and under the cabinet ceiling.
	mwplkAddBox(b.trim, 0, lay.yUpperShelf-shelfT*0.5-0.010, ledZ-0.02, lay.innerW*0.76, 0.018, 0.026)
	mwplkAddBox(b.light, 0, lay.yUpperShelf-shelfT*0.5-0.018, ledZ-0.02, lay.innerW*0.72, 0.008, 0.016)
	mwplkAddBox(b.light, 0, lay.yCeiling-0.010, ledZ-0.02, lay.innerW*0.64, 0.010, 0.018)

	if opts.Style == "scifi" {
		// Vertical glowing cyan backboard channel strips inside the rifle bay.
		for _, sx := range []float64{-0.28, 0.28} {
			mwplkAddBox(b.light, sx*lay.innerW, ledY, lay.zBackInner+0.012, 0.014, bayH*0.86, 0.008)
		}
	}
}

// ============================================================================
// Rifles, Energy Carbines & Shotguns
// ============================================================================

func mwplkBuildWeaponRow(b *mwplkBuilder, lay mwplkLayout, opts mwplkOptions) {
	// Scale weapon slot count with cabinet width (default 1.20m -> 4 rifles).
	count := int(math.Round(lay.innerW / 0.27))
	if count < 3 {
		count = 3
	}
	if count > 6 {
		count = 6
	}

	bayBottom := lay.yLowerShelf + 0.026
	bayH := lay.yUpperShelf - lay.yLowerShelf - 0.06
	restY := lay.yLowerShelf + (lay.yUpperShelf-lay.yLowerShelf)*0.68
	restZ := lay.zBackInner + lay.innerD*0.24
	weaponZ := lay.zBackInner + lay.innerD*0.42

	slotW := (lay.innerW - 0.12) / float64(count)

	// Divider fins on buttstock tray & barrel-rest U-forks between slots.
	for i := 0; i <= count; i++ {
		dx := -lay.innerW*0.5 + 0.06 + float64(i)*slotW
		mwplkAddBox(b.padding, dx, bayBottom+0.022, weaponZ, 0.016, 0.044, lay.innerD*0.58)
		mwplkAddBox(b.padding, dx, restY, restZ+0.048, 0.018, 0.026, 0.072)
	}

	rifleH := math.Min(bayH*0.92, 0.96)
	for i := 0; i < count; i++ {
		wx := -lay.innerW*0.5 + 0.06 + (float64(i)+0.5)*slotW
		wx += b.rng.rangeF(-0.005, 0.005)
		yaw := b.rng.rangeF(-0.05, 0.05)

		switch opts.Style {
		case "scifi":
			mwplkAddSciFiCarbine(b, wx, bayBottom, weaponZ, rifleH, yaw)
		case "police":
			if i%2 == 0 {
				mwplkAddPoliceShotgun(b, wx, bayBottom, weaponZ, rifleH, yaw)
			} else {
				mwplkAddAssaultRifle(b, wx, bayBottom, weaponZ, rifleH*0.95, yaw)
			}
		default:
			mwplkAddAssaultRifle(b, wx, bayBottom, weaponZ, rifleH, yaw)
		}
		b.weaponCount++
	}
}

// mwplkAddAssaultRifle builds a vertical tactical assault rifle standing on its buttstock.
// Local rifle coordinates: Y up from buttstock (0) to muzzle (h), Z forward (magazine & grip face +Z).
func mwplkAddAssaultRifle(b *mwplkBuilder, x, y0, z, h, yaw float64) {
	tr := mwplkNewYawFrame(x, y0, z, yaw)
	s := h / 0.92

	// Buttstock & rubber recoil pad.
	mwplkAddYawBox(b.padding, tr, 0, 0.012*s, 0.008*s, 0.040*s, 0.024*s, 0.115*s)
	mwplkAddYawBox(b.polymer, tr, 0, 0.085*s, -0.004*s, 0.036*s, 0.130*s, 0.095*s)
	// Buffer tube connecting stock to receiver.
	mwplkAddYawCylinder(b.gunMetal, tr, 0, 0.140*s, -0.018*s, 0, 0.255*s, -0.018*s, 0.016*s, 0.016*s, 10, true, true)

	// Lower & upper receiver.
	mwplkAddYawBox(b.gunMetal, tr, 0, 0.345*s, 0.002*s, 0.044*s, 0.200*s, 0.072*s)
	// Top Picatinny rail along receiver.
	mwplkAddYawBox(b.trim, tr, 0, 0.355*s, -0.038*s, 0.024*s, 0.190*s, 0.014*s)

	// Pistol grip angled toward +Z.
	mwplkAddYawRotBox(b.polymer, tr, 0, 0.260*s, 0.068*s, 0.030*s, 0.098*s, 0.036*s, 0.42, 0, 0)
	// Trigger guard loop.
	mwplkAddYawBox(b.gunMetal, tr, 0, 0.315*s, 0.048*s, 0.014*s, 0.044*s, 0.028*s)

	// Curved 30-round magazine protruding toward +Z.
	mwplkAddYawRotBox(b.polymer, tr, 0, 0.398*s, 0.095*s, 0.026*s, 0.064*s, 0.145*s, -0.18, 0, 0)
	mwplkAddYawBox(b.trim, tr, 0, 0.408*s, 0.165*s, 0.030*s, 0.068*s, 0.016*s)

	// Tactical optical scope mounted on the back (-Z) top rail.
	mwplkAddYawBox(b.gunMetal, tr, 0, 0.360*s, -0.056*s, 0.022*s, 0.068*s, 0.024*s)
	mwplkAddYawCylinder(b.gunMetal, tr, 0, 0.305*s, -0.076*s, 0, 0.425*s, -0.076*s, 0.020*s, 0.023*s, 10, true, true)

	// Ventilated tactical handguard / shroud.
	mwplkAddYawBox(b.polymer, tr, 0, 0.565*s, -0.008*s, 0.046*s, 0.240*s, 0.054*s)
	mwplkAddYawBox(b.gunMetal, tr, 0, 0.565*s, -0.038*s, 0.022*s, 0.230*s, 0.012*s)
	// Angled foregrip on handguard.
	mwplkAddYawRotBox(b.polymer, tr, 0, 0.565*s, 0.038*s, 0.026*s, 0.072*s, 0.028*s, 0.25, 0, 0)

	// Steel barrel, gas block, and slotted flash hider.
	mwplkAddYawCylinder(b.gunMetal, tr, 0, 0.670*s, -0.014*s, 0, 0.875*s, -0.014*s, 0.011*s, 0.010*s, 10, true, true)
	mwplkAddYawBox(b.gunMetal, tr, 0, 0.720*s, -0.010*s, 0.026*s, 0.032*s, 0.036*s)
	mwplkAddYawCylinder(b.chrome, tr, 0, 0.865*s, -0.014*s, 0, 0.920*s, -0.014*s, 0.014*s, 0.013*s, 10, true, true)
}

// mwplkAddSciFiCarbine builds a vertical futuristic pulse/energy carbine with glowing cyan plasma coils.
func mwplkAddSciFiCarbine(b *mwplkBuilder, x, y0, z, h, yaw float64) {
	tr := mwplkNewYawFrame(x, y0, z, yaw)
	s := h / 0.90

	// Rubberized energy stock pad & angled white-ceramic bullpup chassis.
	mwplkAddYawBox(b.padding, tr, 0, 0.014*s, 0.005*s, 0.046*s, 0.028*s, 0.125*s)
	mwplkAddYawBox(b.trim, tr, 0, 0.170*s, 0.002*s, 0.052*s, 0.290*s, 0.112*s)
	mwplkAddYawBox(b.body, tr, 0, 0.340*s, -0.006*s, 0.056*s, 0.220*s, 0.092*s)

	// Glowing cyan plasma charge core & side capacitor strips.
	mwplkAddYawBox(b.light, tr, 0, 0.220*s, 0.044*s, 0.058*s, 0.120*s, 0.022*s)
	mwplkAddYawBox(b.light, tr, 0, 0.455*s, -0.012*s, 0.054*s, 0.150*s, 0.016*s)

	// Forward ergonomic grip & trigger guard.
	mwplkAddYawRotBox(b.polymer, tr, 0, 0.355*s, 0.072*s, 0.032*s, 0.115*s, 0.038*s, 0.36, 0, 0)
	mwplkAddYawBox(b.trim, tr, 0, 0.460*s, 0.068*s, 0.028*s, 0.090*s, 0.052*s)

	// Holographic reflex optic hood on rear-facing top spine (-Z).
	mwplkAddYawBox(b.body, tr, 0, 0.380*s, -0.068*s, 0.036*s, 0.095*s, 0.044*s)
	mwplkAddYawBox(b.light, tr, 0, 0.380*s, -0.078*s, 0.024*s, 0.012*s, 0.016*s)

	// Twin parallel railgun barrel shroud + glowing accelerator coils.
	mwplkAddYawBox(b.trim, tr, 0, 0.625*s, -0.010*s, 0.050*s, 0.310*s, 0.062*s)
	mwplkAddYawBox(b.gunMetal, tr, 0, 0.720*s, -0.028*s, 0.024*s, 0.300*s, 0.020*s)
	mwplkAddYawBox(b.gunMetal, tr, 0, 0.720*s, 0.010*s, 0.024*s, 0.300*s, 0.020*s)
	for i := 0; i < 3; i++ {
		cy := (0.610 + float64(i)*0.085) * s
		mwplkAddYawBox(b.light, tr, 0, cy, -0.009*s, 0.054*s, 0.022*s, 0.026*s)
	}
	// Muzzle emitter ring.
	mwplkAddYawCylinder(b.chrome, tr, 0, 0.850*s, -0.009*s, 0, 0.900*s, -0.009*s, 0.020*s, 0.016*s, 10, true, true)
}

// mwplkAddPoliceShotgun builds a vertical pump-action tactical shotgun with tubular under-barrel magazine.
func mwplkAddPoliceShotgun(b *mwplkBuilder, x, y0, z, h, yaw float64) {
	tr := mwplkNewYawFrame(x, y0, z, yaw)
	s := h / 0.94

	// Buttstock & recoil pad.
	mwplkAddYawBox(b.padding, tr, 0, 0.012*s, 0.006*s, 0.042*s, 0.024*s, 0.118*s)
	mwplkAddYawRotBox(b.polymer, tr, 0, 0.125*s, 0.006*s, 0.038*s, 0.215*s, 0.084*s, -0.06, 0, 0)
	// Angled grip wrist.
	mwplkAddYawRotBox(b.polymer, tr, 0, 0.255*s, 0.032*s, 0.034*s, 0.085*s, 0.042*s, 0.32, 0, 0)

	// Heavy steel receiver with ejection port trim.
	mwplkAddYawBox(b.gunMetal, tr, 0, 0.390*s, -0.004*s, 0.044*s, 0.215*s, 0.064*s)
	mwplkAddYawBox(b.chrome, tr, 0.023*s, 0.405*s, -0.004*s, 0.004*s, 0.072*s, 0.022*s)
	// Ghost-ring rear sight on top (-Z).
	mwplkAddYawBox(b.gunMetal, tr, 0, 0.370*s, -0.044*s, 0.024*s, 0.036*s, 0.020*s)

	// Ribbed polymer pump-action forend.
	mwplkAddYawCylinder(b.polymer, tr, 0, 0.545*s, 0.016*s, 0, 0.725*s, 0.016*s, 0.025*s, 0.025*s, 12, true, true)
	for i := 0; i < 4; i++ {
		ry := (0.570 + float64(i)*0.042) * s
		mwplkAddYawCylinder(b.padding, tr, 0, ry, 0.016*s, 0, ry+0.012*s, 0.016*s, 0.027*s, 0.027*s, 12, true, true)
	}

	// Main steel barrel (-Z side) + tubular under-barrel magazine (+Z side) + barrel clamp.
	mwplkAddYawCylinder(b.gunMetal, tr, 0, 0.490*s, -0.016*s, 0, 0.940*s, -0.016*s, 0.013*s, 0.012*s, 10, true, true)
	mwplkAddYawCylinder(b.gunMetal, tr, 0, 0.490*s, 0.016*s, 0, 0.885*s, 0.016*s, 0.013*s, 0.013*s, 10, true, true)
	mwplkAddYawBox(b.chrome, tr, 0, 0.840*s, 0.000*s, 0.030*s, 0.024*s, 0.056*s)
	// Brass bead front sight.
	mwplkAddYawBox(b.gear, tr, 0, 0.922*s, -0.032*s, 0.010*s, 0.016*s, 0.014*s)
}

// mwplkAddHolsteredPistol builds a compact sidearm seated inside a molded holster on the lower tray.
func mwplkAddHolsteredPistol(b *mwplkBuilder, x, y0, z, yaw float64, isSciFi bool) {
	tr := mwplkNewYawFrame(x, y0, z, yaw)
	// Molded holster shell.
	mwplkAddYawBox(b.padding, tr, 0, 0.042, 0, 0.046, 0.084, 0.110)
	// Pistol slide protruding upward/forward.
	mwplkAddYawBox(b.gunMetal, tr, 0, 0.098, -0.010, 0.030, 0.036, 0.145)
	if isSciFi {
		mwplkAddYawBox(b.light, tr, 0, 0.102, -0.020, 0.033, 0.010, 0.075)
	}
	// Pistol grip protruding toward +Z.
	mwplkAddYawRotBox(b.polymer, tr, 0, 0.068, 0.055, 0.028, 0.085, 0.038, 0.34, 0, 0)
}

// ============================================================================
// Lower Compartment & Upper Shelf Gear
// ============================================================================

func mwplkBuildLowerCompartment(b *mwplkBuilder, lay mwplkLayout, opts mwplkOptions) {
	lowH := lay.yLowerShelf - lay.yFloor - 0.016
	floorY := lay.yFloor + 0.006
	midZ := lay.zBackInner + lay.innerD*0.48

	switch opts.Style {
	case "police":
		// Lockable heavy steel evidence/ammo drawer occupying the bottom 62% of the lower bay.
		drawerH := lowH * 0.62
		drawerW := lay.innerW - 0.036
		drawerD := lay.innerD - 0.04
		drawerZ := lay.zBackInner + drawerD*0.5 + 0.01
		mwplkAddBox(b.body, 0, floorY+drawerH*0.5, drawerZ, drawerW, drawerH, drawerD)
		// Drawer recessed front faceplate.
		faceZ := drawerZ + drawerD*0.5 + 0.008
		mwplkAddBox(b.trim, 0, floorY+drawerH*0.5, faceZ, drawerW-0.016, drawerH-0.018, 0.016)
		// Chrome pull bar.
		mwplkAddBox(b.chrome, 0, floorY+drawerH*0.56, faceZ+0.024, drawerW*0.32, 0.016, 0.014)
		for _, sx := range []float64{-1, 1} {
			mwplkAddBox(b.chrome, sx*drawerW*0.14, floorY+drawerH*0.56, faceZ+0.014, 0.014, 0.016, 0.018)
		}
		// Brass evidence label frame & chrome key lock cylinder.
		mwplkAddBox(b.gear, 0, floorY+drawerH*0.30, faceZ+0.010, 0.11, 0.036, 0.006)
		mwplkAddCylinder(b.chrome, drawerW*0.36, floorY+drawerH*0.56, faceZ+0.004, drawerW*0.36, floorY+drawerH*0.56, faceZ+0.018, 0.014, 0.014, 10, true, true)

		// Upper pistol & magazine tray sitting above the drawer.
		trayY := floorY + drawerH + 0.010
		mwplkAddBox(b.padding, 0, trayY, midZ, drawerW-0.02, 0.012, lay.innerD*0.64)
		mwplkAddHolsteredPistol(b, -lay.innerW*0.24, trayY+0.006, midZ, 0.12, false)
		mwplkAddHolsteredPistol(b, lay.innerW*0.24, trayY+0.006, midZ, -0.12, false)
		// Spare magazine row in the middle.
		for i := -2; i <= 2; i++ {
			mwplkAddBox(b.polymer, float64(i)*0.036, trayY+0.036, midZ, 0.022, 0.062, 0.044)
		}

	case "scifi":
		// Mid-shelf divider in the lower bay for plasma energy cells & holstered sidearms.
		midY := floorY + lowH*0.52
		mwplkAddBox(b.trim, 0, midY, midZ, lay.innerW-0.016, 0.018, lay.innerD*0.80)
		// Row of cylindrical plasma battery cells on bottom deck.
		cellCount := 4
		for i := 0; i < cellCount; i++ {
			t := (float64(i) + 0.5) / float64(cellCount)
			cx := -lay.innerW*0.38 + t*lay.innerW*0.76
			mwplkAddPlasmaCell(b, cx, floorY, midZ, math.Min(lowH*0.44, 0.19))
		}
		// Holstered sci-fi sidearms & spare energy clips on mid-shelf.
		mwplkAddHolsteredPistol(b, -lay.innerW*0.26, midY+0.009, midZ, 0.15, true)
		mwplkAddHolsteredPistol(b, lay.innerW*0.26, midY+0.009, midZ, -0.15, true)
		for i := -1; i <= 1; i++ {
			mwplkAddBox(b.gear, float64(i)*0.055, midY+0.034, midZ, 0.032, 0.050, 0.075)
			mwplkAddBox(b.light, float64(i)*0.055, midY+0.038, midZ+0.039, 0.018, 0.016, 0.006)
		}

	default: // military
		// Mid ammo-magazine shelf + olive ammo cans on bottom floor + holstered pistols.
		midY := floorY + lowH*0.54
		mwplkAddBox(b.trim, 0, midY, midZ, lay.innerW-0.016, 0.018, lay.innerD*0.80)

		// Two olive-drab steel ammo cans on the bottom floor.
		canW := math.Min(0.28, lay.innerW*0.34)
		canH := math.Min(lowH*0.44, 0.19)
		canD := math.Min(0.16, lay.innerD*0.42)
		mwplkAddAmmoCan(b, -lay.innerW*0.22, floorY, midZ, canW, canH, canD, b.rng.rangeF(-0.08, 0.08))
		mwplkAddAmmoCan(b, lay.innerW*0.22, floorY, midZ, canW, canH, canD, b.rng.rangeF(-0.08, 0.08))

		// Magazine row & 2 holstered pistols on the lower magazine shelf.
		mwplkAddHolsteredPistol(b, -lay.innerW*0.30, midY+0.009, midZ, 0.18, false)
		mwplkAddHolsteredPistol(b, lay.innerW*0.30, midY+0.009, midZ, -0.18, false)
		for i := -2; i <= 2; i++ {
			mx := float64(i) * 0.044
			mwplkAddRotBox(b.polymer, mx, midY+0.052, midZ, 0.024, 0.084, 0.052, -0.14, 0, 0)
		}
	}
}

func mwplkBuildUpperShelfGear(b *mwplkBuilder, lay mwplkLayout, opts mwplkOptions) {
	shelfTop := lay.yUpperShelf + 0.012
	availH := lay.yCeiling - shelfTop - 0.02
	midZ := lay.zBackInner + lay.innerD*0.46

	switch opts.Style {
	case "military":
		// Two olive-drab ammo cans on the left half, two domed tactical helmets on the right half.
		canW := math.Min(0.22, lay.innerW*0.22)
		canH := math.Min(availH*0.62, 0.18)
		canD := math.Min(0.15, lay.innerD*0.38)
		mwplkAddAmmoCan(b, -lay.innerW*0.32, shelfTop, midZ-0.02, canW, canH, canD, 0.06)
		mwplkAddAmmoCan(b, -lay.innerW*0.10, shelfTop, midZ+0.02, canW, canH, canD, -0.05)

		helmR := math.Min(0.115, math.Min(lay.innerW*0.12, availH*0.44))
		mwplkAddTacticalHelmet(b, lay.innerW*0.14, shelfTop, midZ, helmR, b.rng.rangeF(-0.2, 0.2))
		mwplkAddTacticalHelmet(b, lay.innerW*0.35, shelfTop, midZ, helmR, b.rng.rangeF(-0.2, 0.2))

	case "scifi":
		// Charging dock rail with 4 glowing plasma battery cells + tactical datapad.
		mwplkAddBox(b.trim, 0, shelfTop+0.014, midZ, lay.innerW*0.84, 0.028, lay.innerD*0.48)
		cellH := math.Min(availH*0.72, 0.22)
		for i := 0; i < 4; i++ {
			t := (float64(i) + 0.5) / 4.0
			cx := -lay.innerW*0.34 + t*lay.innerW*0.68
			mwplkAddPlasmaCell(b, cx, shelfTop+0.028, midZ, cellH)
		}

	case "police":
		// Two locked precinct ammo/gear cases + tactical radio charging dock.
		boxW := math.Min(0.26, lay.innerW*0.26)
		boxH := math.Min(availH*0.58, 0.17)
		boxD := math.Min(0.20, lay.innerD*0.48)
		for _, sx := range []float64{-0.28, 0.0} {
			bx := sx * lay.innerW
			mwplkAddBox(b.trim, bx, shelfTop+boxH*0.5, midZ, boxW, boxH, boxD)
			mwplkAddBox(b.chrome, bx, shelfTop+boxH*0.68, midZ+boxD*0.5+0.006, 0.055, 0.026, 0.012)
			mwplkAddBox(b.gear, bx, shelfTop+boxH*0.35, midZ+boxD*0.5+0.005, 0.075, 0.026, 0.006)
		}
		// Precinct radio charger dock & 2 handheld radios on right side.
		rx := lay.innerW * 0.30
		mwplkAddBox(b.padding, rx, shelfTop+0.022, midZ, 0.18, 0.044, 0.11)
		for _, ox := range []float64{-0.042, 0.042} {
			mwplkAddBox(b.polymer, rx+ox, shelfTop+0.095, midZ, 0.048, 0.125, 0.036)
			mwplkAddCylinder(b.polymer, rx+ox+0.014, shelfTop+0.155, midZ, rx+ox+0.014, shelfTop+0.245, midZ, 0.004, 0.003, 6, true, true)
			mwplkAddBox(b.indicator, rx+ox-0.012, shelfTop+0.045, midZ+0.020, 0.012, 0.008, 0.006)
		}
	}
}

func mwplkAddAmmoCan(b *mwplkBuilder, x, y0, z, w, h, d, yaw float64) {
	tr := mwplkNewYawFrame(x, y0, z, yaw)
	// Main olive steel box body.
	mwplkAddYawBox(b.gear, tr, 0, h*0.46, 0, w, h*0.92, d)
	// Overhanging hinged lid rim.
	mwplkAddYawBox(b.body, tr, 0, h*0.94, 0, w+0.014, h*0.14, d+0.014)
	// Top carry handle.
	mwplkAddYawBox(b.chrome, tr, 0, h+0.018, 0, w*0.42, 0.012, 0.016)
	// Front cam latch clasp.
	mwplkAddYawBox(b.chrome, tr, 0, h*0.72, d*0.5+0.009, 0.034, 0.056, 0.014)
}

func mwplkAddTacticalHelmet(b *mwplkBuilder, x, y0, z, r, yaw float64) {
	// Outer combat helmet dome.
	mwplkAddHelmetDome(b.gear, x, y0+0.016, z, r, r*0.86, r*1.08, 14, 7)
	tr := mwplkNewYawFrame(x, y0, z, yaw)
	// Lower rim edge trim.
	mwplkAddYawBox(b.padding, tr, 0, 0.014, 0, r*1.88, 0.024, r*2.02)
	// Front NVG mount shroud.
	mwplkAddYawBox(b.trim, tr, 0, r*0.44, r*1.02, r*0.36, r*0.34, 0.020)
	// Left & right accessory ARC rails.
	for _, sx := range []float64{-1, 1} {
		mwplkAddYawBox(b.trim, tr, sx*r*0.96, r*0.26, 0.01, 0.016, r*0.22, r*0.95)
	}
}

func mwplkAddPlasmaCell(b *mwplkBuilder, x, y0, z, h float64) {
	r := math.Min(0.044, h*0.24)
	// Bottom & top titanium end caps.
	mwplkAddCylinder(b.gear, x, y0, z, x, y0+h*0.22, z, r*1.06, r*1.06, 12, true, true)
	mwplkAddCylinder(b.gear, x, y0+h*0.78, z, x, y0+h, z, r*1.06, r*1.06, 12, true, true)
	// Glowing cyan central plasma core cylinder.
	mwplkAddCylinder(b.light, x, y0+h*0.20, z, x, y0+h*0.80, z, r*0.82, r*0.82, 12, true, true)
	// 3 external protective alloy ribs around the glowing core.
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2 * math.Pi / 3)
		rx := x + math.Cos(ang)*r*0.98
		rz := z + math.Sin(ang)*r*0.98
		mwplkAddCylinder(b.chrome, rx, y0+h*0.18, rz, rx, y0+h*0.82, rz, r*0.14, r*0.14, 6, true, true)
	}
}

// ============================================================================
// Hinged Double Doors & Locking Hardware
// ============================================================================

func mwplkBuildDoors(b *mwplkBuilder, lay mwplkLayout, opts mwplkOptions) {
	// Door opens from 0° (closed) to 115° (wide open) outward.
	openAngle := opts.Open * (115.0 * math.Pi / 180.0)
	doorGap := 0.008
	doorW := lay.innerW*0.5 - doorGap
	doorH := lay.innerH - 0.012
	doorY0 := lay.yFloor + 0.006
	hingeZ := lay.zFrontOuter - lay.doorT*0.5

	// External barrel hinges on left & right jambs.
	for _, sx := range []float64{-1, 1} {
		hx := sx * (lay.w*0.5 - lay.wallT*0.55)
		for _, f := range []float64{0.16, 0.50, 0.84} {
			hy := doorY0 + doorH*f
			mwplkAddCylinder(b.chrome, hx, hy-0.042, lay.zFrontOuter+0.006, hx, hy+0.042, lay.zFrontOuter+0.006, 0.013, 0.013, 10, true, true)
		}
	}

	// Left door: hinge at (-innerW/2, doorY0, hingeZ), local X extends [0, +doorW], yaw = -openAngle.
	leftFrame := mwplkNewYawFrame(-lay.innerW*0.5, doorY0, hingeZ, -openAngle)
	// Right door: hinge at (+innerW/2, doorY0, hingeZ), local X extends [-doorW, 0], yaw = +openAngle.
	rightFrame := mwplkNewYawFrame(lay.innerW*0.5, doorY0, hingeZ, openAngle)

	mwplkBuildSingleDoor(b, leftFrame, true, doorW, doorH, lay.doorT, opts.Style)
	mwplkBuildSingleDoor(b, rightFrame, false, doorW, doorH, lay.doorT, opts.Style)
}

func mwplkBuildSingleDoor(b *mwplkBuilder, tr mwplkYawFrame, isLeft bool, doorW, doorH, doorT float64, style string) {
	// In local coordinates, door spans x in [0, +doorW] if isLeft, or [-doorW, 0] if !isLeft.
	dir := 1.0
	if !isLeft {
		dir = -1.0
	}
	cx := dir * doorW * 0.5
	innerEdgeX := dir * doorW
	midY := doorH * 0.5

	switch style {
	case "military":
		// Welded olive-drab outer perimeter frame + mid rail, with expanded-mesh steel lattice openings.
		frameW := math.Max(0.048, doorW*0.14)
		// Left & right stiles.
		mwplkAddYawBox(b.body, tr, dir*frameW*0.5, midY, 0, frameW, doorH, doorT)
		mwplkAddYawBox(b.body, tr, dir*(doorW-frameW*0.5), midY, 0, frameW, doorH, doorT)
		// Top, bottom, and center horizontal rails.
		mwplkAddYawBox(b.body, tr, cx, frameW*0.5, 0, doorW, frameW, doorT)
		mwplkAddYawBox(b.body, tr, cx, doorH-frameW*0.5, 0, doorW, frameW, doorT)
		mwplkAddYawBox(b.body, tr, cx, midY, 0, doorW, frameW*1.1, doorT)

		// Expanded-mesh crisscross diagonal steel bars in upper and lower window bays.
		bayW := doorW - 2*frameW
		bayH := (doorH - 3.1*frameW) * 0.5
		if bayW > 0.04 && bayH > 0.08 {
			for _, bayY0 := range []float64{frameW, midY + frameW*0.55} {
				bayMidY := bayY0 + bayH*0.5
				// Vertical and horizontal security mesh grid bars.
				cols := 4
				rows := 6
				for i := 1; i < cols; i++ {
					bx := dir * (frameW + (float64(i)/float64(cols))*bayW)
					mwplkAddYawBox(b.trim, tr, bx, bayMidY, 0, 0.010, bayH, 0.010)
				}
				for j := 1; j < rows; j++ {
					by := bayY0 + (float64(j)/float64(rows))*bayH
					mwplkAddYawBox(b.trim, tr, cx, by, 0, bayW, 0.010, 0.010)
				}
				// Diagonal cross-braces for industrial cage look.
				diagL := math.Hypot(bayW*0.92, bayH*0.92)
				diagAng := math.Atan2(bayH*0.92, bayW*0.92)
				mwplkAddYawRotBox(b.trim, tr, cx, bayMidY, -0.004, diagL, 0.011, 0.008, 0, 0, diagAng)
				mwplkAddYawRotBox(b.trim, tr, cx, bayMidY, -0.004, diagL, 0.011, 0.008, 0, 0, -diagAng)
			}
		}

		// Heavy D-ring handle & padlock hasp near inner edge.
		handleX := innerEdgeX - dir*(frameW*0.65)
		mwplkAddYawBox(b.chrome, tr, handleX, midY, doorT*0.5+0.024, 0.018, 0.14, 0.016)
		mwplkAddYawBox(b.chrome, tr, handleX, midY+0.062, doorT*0.5+0.012, 0.018, 0.016, 0.024)
		mwplkAddYawBox(b.chrome, tr, handleX, midY-0.062, doorT*0.5+0.012, 0.018, 0.016, 0.024)
		// Keypad & status LED on right door center rail.
		if !isLeft {
			kx := innerEdgeX - dir*(doorW*0.32)
			mwplkAddYawBox(b.trim, tr, kx, midY+0.01, doorT*0.5+0.010, 0.072, 0.115, 0.018)
			mwplkAddYawBox(b.indicator, tr, kx, midY+0.048, doorT*0.5+0.019, 0.042, 0.014, 0.006)
			mwplkAddYawBox(b.chrome, tr, kx, midY-0.012, doorT*0.5+0.019, 0.048, 0.056, 0.006)
		}

	case "scifi":
		// Chamfered dark-titanium & ceramic-white armored door with vertical viewport slit & cyan light strip.
		mwplkAddYawBox(b.body, tr, cx, midY, 0, doorW, doorH, doorT)
		// Raised white ceramic upper and lower armor panels.
		mwplkAddYawBox(b.trim, tr, cx, doorH*0.74, doorT*0.5+0.007, doorW*0.86, doorH*0.40, 0.014)
		mwplkAddYawBox(b.trim, tr, cx, doorH*0.24, doorT*0.5+0.007, doorW*0.86, doorH*0.38, 0.014)
		// Recessed vertical viewport glass pane + glowing cyan accent strip.
		vpX := cx + dir*doorW*0.14
		mwplkAddYawBox(b.glass, tr, vpX, doorH*0.64, doorT*0.5+0.015, doorW*0.24, doorH*0.34, 0.006)
		mwplkAddYawBox(b.light, tr, innerEdgeX-dir*0.024, midY, doorT*0.5+0.014, 0.014, doorH*0.72, 0.008)
		// Magnetic locking lugs on the inner door edge.
		for _, f := range []float64{0.25, 0.75} {
			mwplkAddYawBox(b.chrome, tr, innerEdgeX+dir*0.010, doorH*f, 0, 0.024, 0.062, 0.020)
		}
		// Recessed illuminated grip handle.
		hx := innerEdgeX - dir*0.068
		mwplkAddYawBox(b.chrome, tr, hx, midY, doorT*0.5+0.018, 0.020, 0.16, 0.016)
		if !isLeft {
			// Secondary biometric status indicator on right door.
			mwplkAddYawBox(b.trim, tr, cx, midY, doorT*0.5+0.016, 0.088, 0.115, 0.014)
			mwplkAddYawBox(b.indicator, tr, cx, midY+0.020, doorT*0.5+0.024, 0.056, 0.042, 0.006)
		}

	case "police":
		// Thick matte-navy steel vault door slab with raised bevel panel.
		mwplkAddYawBox(b.body, tr, cx, midY, 0, doorW, doorH, doorT)
		mwplkAddYawBox(b.trim, tr, cx, midY, doorT*0.5+0.006, doorW*0.86, doorH*0.90, 0.012)
		mwplkAddYawBox(b.body, tr, cx, midY, doorT*0.5+0.013, doorW*0.76, doorH*0.82, 0.010)

		// Three heavy chrome cylindrical locking bolts protruding from the inner door edge.
		for _, f := range []float64{0.22, 0.50, 0.78} {
			by := doorH * f
			mwplkAddYawCylinder(b.chrome, tr, innerEdgeX-dir*0.01, by, 0, innerEdgeX+dir*0.036, by, 0, 0.016, 0.016, 10, true, true)
		}

		if !isLeft {
			// Chrome 3-spoke vault wheel handle on the right door.
			wx := innerEdgeX - dir*(doorW*0.34)
			wy := midY - 0.02
			wz := doorT*0.5 + 0.058
			// Hub shaft & center cap.
			mwplkAddYawCylinder(b.chrome, tr, wx, wy, doorT*0.5+0.014, wx, wy, wz+0.014, 0.024, 0.022, 12, true, true)
			// Outer torus rim.
			mwplkAddYawTorusZ(b.chrome, tr, wx, wy, wz, 0.086, 0.012, 18, 8)
			// 3 radial spokes.
			for k := 0; k < 3; k++ {
				ang := float64(k)*(2*math.Pi/3) + math.Pi/6
				sx := wx + math.Cos(ang)*0.084
				sy := wy + math.Sin(ang)*0.084
				mwplkAddYawCylinder(b.chrome, tr, wx, wy, wz, sx, sy, wz, 0.010, 0.010, 8, true, true)
			}
			// Chrome combination dial above the wheel handle.
			dy := wy + 0.175
			mwplkAddYawCylinder(b.trim, tr, wx, dy, doorT*0.5+0.016, wx, dy, doorT*0.5+0.032, 0.044, 0.042, 16, true, true)
			mwplkAddYawCylinder(b.chrome, tr, wx, dy, doorT*0.5+0.030, wx, dy, doorT*0.5+0.046, 0.030, 0.026, 14, true, true)
			// Electronic backup keypad + armed indicator LED.
			ky := dy + 0.125
			mwplkAddYawBox(b.trim, tr, wx, ky, doorT*0.5+0.022, 0.074, 0.088, 0.016)
			mwplkAddYawBox(b.indicator, tr, wx, ky+0.028, doorT*0.5+0.031, 0.044, 0.012, 0.005)
			mwplkAddYawBox(b.chrome, tr, wx, ky-0.010, doorT*0.5+0.031, 0.050, 0.042, 0.005)
		} else {
			// Left door secondary chrome grab handle & precinct shield plaque.
			hx := innerEdgeX - dir*(doorW*0.26)
			mwplkAddYawBox(b.chrome, tr, hx, midY, doorT*0.5+0.032, 0.018, 0.16, 0.016)
			mwplkAddYawBox(b.chrome, tr, hx, midY+0.070, doorT*0.5+0.020, 0.018, 0.016, 0.024)
			mwplkAddYawBox(b.chrome, tr, hx, midY-0.070, doorT*0.5+0.020, 0.018, 0.016, 0.024)
			mwplkAddYawBox(b.gear, tr, cx, doorH*0.72, doorT*0.5+0.020, 0.085, 0.105, 0.008)
		}
	}
}
