package meshfo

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

var MeshfortuneboxCommand = &clikit.Command{
	Name:    "meshfortunebox",
	Summary: "Generate procedural fortune-teller automaton booth, Shinto omikuji box, and steampunk oracle cabinet GLBs",
	Define:  mftbDefine,
}

const (
	mftbDefaultStyle = "automaton"
	mftbDefaultLit   = true
	mftbDefaultSeed  = int64(1)
)

type mftbSlot int

const (
	mftbSlotWood mftbSlot = iota
	mftbSlotWoodAccent
	mftbSlotBrass
	mftbSlotFabric
	mftbSlotGlass
	mftbSlotParchment
	mftbSlotAccent
	mftbSlotCrystal
	mftbSlotBulb
	mftbSlotCount
)

type mftbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mftbReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mftbResult struct {
	clikit.Result
	mftbReport
}

func mftbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mftbDefaultStyle, "fortune cabinet `style`: automaton, omikuji, or oracle")
	fs.Float64Var(&width, "width", 0, "overall cabinet `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall cabinet `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall cabinet `height` in meters (0 uses style default)")
	fs.BoolVar(&lit, "lit", mftbDefaultLit, "enable glowing crystal ball, marquee bulbs, and shrine lantern lights")
	fs.Int64Var(&seed, "seed", mftbDefaultSeed, "deterministic PRNG `seed` for slip, drapery, and clockwork variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh fortunebox takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh fortunebox needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "automaton", "omikuji", "oracle":
		default:
			return clikit.Usagef("-style must be automaton, omikuji, or oracle, got %q", style)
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

		opts := mftbOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mftbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mftbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshfortunebox"},
			mftbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lit=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mftbDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "omikuji":
		return 1.18, 0.68, 1.64
	case "oracle":
		return 1.10, 0.88, 2.30
	default: // automaton
		return 1.04, 0.86, 2.24
	}
}

// mftbRNG is a deterministic splitmix64 PRNG so outputs never vary across platforms.
type mftbRNG struct {
	state uint64
}

func mftbNewRNG(seed int64) *mftbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mftbRNG{state: s}
}

func (r *mftbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mftbRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mftbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mftbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mftbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mftbCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mftbRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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

func (m *mftbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mftbNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mftbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mftbSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

// addBox appends an axis-aligned closed box [x0,x1] x [y0,y1] x [z0,z1] with outward normals.
func (m *mftbSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	w, h, d := x1-x0, y1-y0, z1-z0

	// +Z front
	a := m.addVertex(x0, y0, z1, 0, 0, 1, 0, 0)
	b := m.addVertex(x1, y0, z1, 0, 0, 1, w, 0)
	c := m.addVertex(x1, y1, z1, 0, 0, 1, w, h)
	e := m.addVertex(x0, y1, z1, 0, 0, 1, 0, h)
	m.addQuad(a, b, c, e)

	// -Z back
	a = m.addVertex(x1, y0, z0, 0, 0, -1, 0, 0)
	b = m.addVertex(x0, y0, z0, 0, 0, -1, w, 0)
	c = m.addVertex(x0, y1, z0, 0, 0, -1, w, h)
	e = m.addVertex(x1, y1, z0, 0, 0, -1, 0, h)
	m.addQuad(a, b, c, e)

	// +X right
	a = m.addVertex(x1, y0, z1, 1, 0, 0, 0, 0)
	b = m.addVertex(x1, y0, z0, 1, 0, 0, d, 0)
	c = m.addVertex(x1, y1, z0, 1, 0, 0, d, h)
	e = m.addVertex(x1, y1, z1, 1, 0, 0, 0, h)
	m.addQuad(a, b, c, e)

	// -X left
	a = m.addVertex(x0, y0, z0, -1, 0, 0, 0, 0)
	b = m.addVertex(x0, y0, z1, -1, 0, 0, d, 0)
	c = m.addVertex(x0, y1, z1, -1, 0, 0, d, h)
	e = m.addVertex(x0, y1, z0, -1, 0, 0, 0, h)
	m.addQuad(a, b, c, e)

	// +Y top
	a = m.addVertex(x0, y1, z1, 0, 1, 0, 0, 0)
	b = m.addVertex(x1, y1, z1, 0, 1, 0, w, 0)
	c = m.addVertex(x1, y1, z0, 0, 1, 0, w, d)
	e = m.addVertex(x0, y1, z0, 0, 1, 0, 0, d)
	m.addQuad(a, b, c, e)

	// -Y bottom
	a = m.addVertex(x0, y0, z0, 0, -1, 0, 0, 0)
	b = m.addVertex(x1, y0, z0, 0, -1, 0, w, 0)
	c = m.addVertex(x1, y0, z1, 0, -1, 0, w, d)
	e = m.addVertex(x0, y0, z1, 0, -1, 0, 0, d)
	m.addQuad(a, b, c, e)
}

// addRotatedBox appends a box centered at (cx,cy,cz) with dimensions (sx,sy,sz) rotated by Euler (rx,ry,rz).
func (m *mftbSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	type face struct {
		n    [3]float64
		pts  [4][3]float64
		uLen float64
		vLen float64
	}
	faces := []face{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, sx, sy},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, sx, sy},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, sz, sy},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, sz, sy},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, sx, sz},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, sx, sz},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := mftbRotateXYZ(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := mftbRotateXYZ(f.pts[i][0], f.pts[i][1], f.pts[i][2], rx, ry, rz)
			idx[i] = m.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, uvs[i][0]*f.uLen, uvs[i][1]*f.vLen)
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// addCylinder appends a vertical cylinder/frustum along Y from y0 to y1.
func (m *mftbSubmesh) addCylinder(cx, y0, y1, cz, rBottom, rTop float64, segs int, capBottom, capTop bool) {
	if segs < 3 || y1 <= y0 || (rBottom <= 0 && rTop <= 0) {
		return
	}
	h := y1 - y0
	slope := (rBottom - rTop) / h
	ringB := make([]uint32, segs+1)
	ringT := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mftbNormalize3(ca, slope, sa)
		ringB[i] = m.addVertex(cx+rBottom*ca, y0, cz+rBottom*sa, nx, ny, nz, u, 0)
		ringT[i] = m.addVertex(cx+rTop*ca, y1, cz+rTop*sa, nx, ny, nz, u, h)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ringB[i], ringT[i], ringT[i+1], ringB[i+1])
	}
	if capBottom && rBottom > 1e-6 {
		center := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		pts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts[i] = m.addVertex(cx+rBottom*ca, y0, cz+rBottom*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, pts[i], pts[i+1])
		}
	}
	if capTop && rTop > 1e-6 {
		center := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		pts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts[i] = m.addVertex(cx+rTop*ca, y1, cz+rTop*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, pts[i+1], pts[i])
		}
	}
}

// addCylinderBetween appends an oriented cylinder from point A to point B.
func (m *mftbSubmesh) addCylinderBetween(ax, ay, az, bx, by, bz, rA, rB float64, segs int, capEnds bool) {
	dx, dy, dz := bx-ax, by-ay, bz-az
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if segs < 3 || length < 1e-6 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length
	// Build orthonormal basis (tx, ty, tz) and (bxv, byv, bzv) perpendicular to axis u.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	tx, ty, tz := mftbCross(refX, refY, refZ, ux, uy, uz)
	tx, ty, tz = mftbNormalize3(tx, ty, tz)
	vx, vy, vz := mftbCross(ux, uy, uz, tx, ty, tz)
	vx, vy, vz = mftbNormalize3(vx, vy, vz)

	slope := (rA - rB) / length
	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		uFrac := float64(i) / float64(segs)
		ang := uFrac * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ca*tx + sa*vx
		ry := ca*ty + sa*vy
		rz := ca*tz + sa*vz
		nx, ny, nz := mftbNormalize3(rx+slope*ux, ry+slope*uy, rz+slope*uz)
		ringA[i] = m.addVertex(ax+rA*rx, ay+rA*ry, az+rA*rz, nx, ny, nz, uFrac, 0)
		ringB[i] = m.addVertex(bx+rB*rx, by+rB*ry, bz+rB*rz, nx, ny, nz, uFrac, length)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ringA[i], ringA[i+1], ringB[i+1], ringB[i])
	}
	if capEnds {
		if rA > 1e-6 {
			cA := m.addVertex(ax, ay, az, -ux, -uy, -uz, 0.5, 0.5)
			pts := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rx := ca*tx + sa*vx
				ry := ca*ty + sa*vy
				rz := ca*tz + sa*vz
				pts[i] = m.addVertex(ax+rA*rx, ay+rA*ry, az+rA*rz, -ux, -uy, -uz, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				m.addTri(cA, pts[i+1], pts[i])
			}
		}
		if rB > 1e-6 {
			cB := m.addVertex(bx, by, bz, ux, uy, uz, 0.5, 0.5)
			pts := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rx := ca*tx + sa*vx
				ry := ca*ty + sa*vy
				rz := ca*tz + sa*vz
				pts[i] = m.addVertex(bx+rB*rx, by+rB*ry, bz+rB*rz, ux, uy, uz, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				m.addTri(cB, pts[i], pts[i+1])
			}
		}
	}
}

// addSphere appends an ellipsoid centered at (cx,cy,cz) with semi-axes (rx,ry,rz).
func (m *mftbSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 4 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			dx, dy, dz := sp*ct, cp, sp*st
			nx, ny, nz := mftbNormalize3(dx/rx, dy/ry, dz/rz)
			grid[r][s] = m.addVertex(cx+rx*dx, cy+ry*dy, cz+rz*dz, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r+1][s]
			c := grid[r+1][s+1]
			d := grid[r][s+1]
			if r > 0 {
				m.addTri(a, d, b)
			}
			if r < rings-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

// addTorus appends a torus centered at (cx,cy,cz). axis: 0=X, 1=Y, 2=Z.
func (m *mftbSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, axis int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rr := majorR + minorR*cp
			// Local torus with symmetry axis = Y
			lx, ly, lz := rr*ct, minorR*sp, rr*st
			lnx, lny, lnz := cp*ct, sp, cp*st
			var px, py, pz, nx, ny, nz float64
			switch axis {
			case 0: // symmetry axis X
				px, py, pz = ly, lx, lz
				nx, ny, nz = lny, lnx, lnz
			case 2: // symmetry axis Z
				px, py, pz = lx, lz, ly
				nx, ny, nz = lnx, lnz, lny
			default: // symmetry axis Y
				px, py, pz = lx, ly, lz
				nx, ny, nz = lnx, lny, lnz
			}
			grid[i][j] = m.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// addGear appends a toothed clockwork gear lying in the XY plane centered at (cx,cy,cz).
func (m *mftbSubmesh) addGear(cx, cy, cz, rootR, tipR, thickness float64, teeth int, rotZ float64) {
	if teeth < 6 || rootR <= 0 || tipR <= rootR || thickness <= 0 {
		return
	}
	// Hub cylinder along Z using addCylinderBetween.
	hz := thickness * 0.5
	m.addCylinderBetween(cx, cy, cz-hz, cx, cy, cz+hz, rootR, rootR, teeth*2, true)
	toothW := (2 * math.Pi * rootR / float64(teeth)) * 0.44
	toothH := tipR - rootR
	midR := rootR + toothH*0.48
	for i := 0; i < teeth; i++ {
		ang := rotZ + float64(i)/float64(teeth)*2*math.Pi
		tx := cx + midR*math.Cos(ang)
		ty := cy + midR*math.Sin(ang)
		m.addRotatedBox(tx, ty, cz, toothH*1.08, toothW, thickness*0.92, 0, 0, ang)
	}
}

// addHexCrystal appends a double-terminated hexagonal crystal centered at (cx,cy,cz).
func (m *mftbSubmesh) addHexCrystal(cx, cy, cz, radius, bodyH, tipH float64) {
	yBot := cy - bodyH*0.5
	yTop := cy + bodyH*0.5
	// Hexagonal shaft
	m.addCylinder(cx, yBot, yTop, cz, radius, radius, 6, false, false)
	// Upper pyramid tip
	m.addCylinder(cx, yTop, yTop+tipH, cz, radius, 0.001, 6, false, true)
	// Lower pyramid tip
	m.addCylinder(cx, yBot-tipH, yBot, cz, 0.001, radius, 6, true, false)
}

type mftbBuilder struct {
	slots [mftbSlotCount]*mftbSubmesh
	rng   *mftbRNG
}

func mftbNewBuilder(seed int64) *mftbBuilder {
	b := &mftbBuilder{rng: mftbNewRNG(seed)}
	for i := range b.slots {
		b.slots[i] = &mftbSubmesh{}
	}
	return b
}

// mftbBuildAutomaton builds the iconic boardwalk Zoltar-style fortune-teller automaton booth.
// Natural dimensions: width=1.04m, depth=0.86m, height=2.24m.
func mftbBuildAutomaton(b *mftbBuilder) {
	wood := b.slots[mftbSlotWood]
	trim := b.slots[mftbSlotWoodAccent]
	brass := b.slots[mftbSlotBrass]
	velvet := b.slots[mftbSlotFabric]
	glass := b.slots[mftbSlotGlass]
	paper := b.slots[mftbSlotParchment]
	skin := b.slots[mftbSlotAccent]
	crystal := b.slots[mftbSlotCrystal]
	bulb := b.slots[mftbSlotBulb]

	w, d := 1.04, 0.86
	hw, hd := w*0.5, d*0.5

	// 1. Stepped plinth base & bun feet (y: 0.00 .. 0.14).
	for _, sx := range []float64{-hw + 0.08, hw - 0.08} {
		for _, sz := range []float64{-hd + 0.08, hd - 0.08} {
			trim.addSphere(sx, 0.025, sz, 0.048, 0.026, 0.048, 8, 12)
		}
	}
	trim.addBox(-hw-0.02, 0.03, -hd-0.02, hw+0.02, 0.09, hd+0.02)
	wood.addBox(-hw, 0.09, -hd, hw, 0.14, hd)
	brass.addBox(-hw-0.006, 0.125, -hd-0.006, hw+0.006, 0.142, hd+0.006)

	// 2. Lower mahogany cabinet pedestal (y: 0.14 .. 0.96).
	pedW, pedD := w*0.94, d*0.92
	hpw, hpd := pedW*0.5, pedD*0.5
	wood.addBox(-hpw, 0.14, -hpd, hpw, 0.94, hpd)

	// Decorative carved panel moldings on front, left, and right of lower pedestal.
	trim.addBox(-hpw+0.08, 0.22, hpd, hpw-0.08, 0.72, hpd+0.018)
	wood.addBox(-hpw+0.11, 0.25, hpd+0.018, hpw-0.11, 0.69, hpd+0.028)
	brass.addBox(-hpw+0.13, 0.27, hpd+0.028, hpw-0.13, 0.285, hpd+0.036)
	brass.addBox(-hpw+0.13, 0.655, hpd+0.028, hpw-0.13, 0.67, hpd+0.036)
	brass.addBox(-hpw+0.13, 0.27, hpd+0.028, -hpw+0.145, 0.67, hpd+0.036)
	brass.addBox(hpw-0.145, 0.27, hpd+0.028, hpw-0.13, 0.67, hpd+0.036)
	// Central brass emblem diamond on lower cabinet front.
	brass.addRotatedBox(0, 0.47, hpd+0.034, 0.11, 0.11, 0.014, 0, 0, math.Pi/4)
	brass.addSphere(0, 0.47, hpd+0.042, 0.026, 0.026, 0.016, 8, 12)

	// Side recessed panels.
	for _, side := range []float64{-1, 1} {
		x0 := side * hpw
		x1 := side * (hpw + 0.016)
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		trim.addBox(x0, 0.22, -hpd+0.08, x1, 0.84, hpd-0.08)
	}

	// Brass corner rosettes on pedestal front.
	for _, rx := range []float64{-hpw + 0.045, hpw - 0.045} {
		for _, ry := range []float64{0.20, 0.88} {
			brass.addSphere(rx, ry, hpd+0.01, 0.022, 0.022, 0.012, 6, 10)
		}
	}

	// 3. Brass coin-slot plate & fortune-card dispensing tray (y: 0.74 .. 0.92, front).
	// Coin-slot plate on right side of upper apron.
	brass.addBox(0.14, 0.77, hpd, 0.34, 0.90, hpd+0.020)
	trim.addBox(0.225, 0.815, hpd+0.020, 0.240, 0.865, hpd+0.028) // vertical coin slot recess
	brass.addCylinderBetween(0.285, 0.84, hpd+0.020, 0.285, 0.84, hpd+0.036, 0.016, 0.014, 10, true)

	// Fortune-card dispenser chute & tray on left-center of upper apron.
	brass.addBox(-0.34, 0.76, hpd, 0.06, 0.89, hpd+0.022)
	trim.addBox(-0.28, 0.81, hpd+0.022, 0.00, 0.85, hpd+0.030) // dispenser slot
	// Angled brass catch lip.
	brass.addRotatedBox(-0.14, 0.765, hpd+0.055, 0.34, 0.018, 0.09, 0.28, 0, 0)
	brass.addBox(-0.31, 0.755, hpd+0.018, -0.295, 0.815, hpd+0.085)
	brass.addBox(0.015, 0.755, hpd+0.018, 0.03, 0.815, hpd+0.085)
	// Protruding printed parchment fortune card resting in tray.
	cardYaw := b.rng.rangeF(-0.12, 0.12)
	paper.addRotatedBox(-0.14, 0.795, hpd+0.058, 0.075, 0.004, 0.115, 0.24, cardYaw, 0)

	// Counter ledge molding separating pedestal and glass showcase (y: 0.94 .. 1.00).
	trim.addBox(-hw-0.015, 0.94, -hd-0.015, hw+0.015, 0.98, hd+0.015)
	brass.addBox(-hw-0.02, 0.975, -hd-0.02, hw+0.02, 0.995, hd+0.02)

	// 4. Upper showcase frame, fluted corner pilasters, back wall & display glass (y: 0.995 .. 1.88).
	caseY0, caseY1 := 0.995, 1.88
	pilX, pilZ := hpw-0.03, hpd-0.03
	for _, sx := range []float64{-pilX, pilX} {
		for _, sz := range []float64{-pilZ, pilZ} {
			// Fluted corner pilaster column with brass capital and base.
			wood.addCylinder(sx, caseY0+0.04, caseY1-0.04, sz, 0.042, 0.040, 12, true, true)
			brass.addCylinder(sx, caseY0, caseY0+0.045, sz, 0.052, 0.044, 12, true, true)
			brass.addCylinder(sx, caseY1-0.045, caseY1, sz, 0.044, 0.054, 12, true, true)
		}
	}
	// Back mahogany cabinet panel.
	wood.addBox(-hpw, caseY0, -hpd, hpw, caseY1, -hpd+0.05)

	// Brass mullions & clear glass showcase panes (front, left, right).
	glassT := 0.008
	// Front glass pane
	glass.addBox(-pilX+0.03, caseY0+0.03, hpd-0.03-glassT, pilX-0.03, caseY1-0.03, hpd-0.03)
	// Left glass pane
	glass.addBox(-hpw+0.03, caseY0+0.03, -pilZ+0.03, -hpw+0.03+glassT, caseY1-0.03, pilZ-0.03)
	// Right glass pane
	glass.addBox(hpw-0.03-glassT, caseY0+0.03, -pilZ+0.03, hpw-0.03, caseY1-0.03, pilZ-0.03)
	// Slender brass window framing rails.
	brass.addBox(-pilX, caseY0+0.01, hpd-0.04, pilX, caseY0+0.032, hpd-0.018)
	brass.addBox(-pilX, caseY1-0.032, hpd-0.04, pilX, caseY1-0.01, hpd-0.018)

	// 5. Crimson velvet interior curtains & fortune table.
	// Pleated back velvet backdrop curtains.
	pleats := 9
	for i := 0; i < pleats; i++ {
		t := float64(i)/float64(pleats-1)*2 - 1 // -1..1
		px := t * (hpw - 0.11)
		r := 0.048 + b.rng.rangeF(-0.004, 0.004)
		velvet.addCylinder(px, caseY0+0.01, caseY1-0.02, -hpd+0.085, r, r*0.95, 10, true, true)
	}
	// Swept side velvet stage drapes with gold tieback cords.
	for _, side := range []float64{-1, 1} {
		// Upper drape bundle
		velvet.addCylinderBetween(side*(hpw-0.09), caseY1-0.03, 0.10, side*(hpw-0.13), 1.42, 0.14, 0.062, 0.048, 10, true)
		// Lower flared drape
		velvet.addCylinderBetween(side*(hpw-0.13), 1.42, 0.14, side*(hpw-0.08), caseY0+0.01, 0.12, 0.046, 0.068, 10, true)
		// Gold tieback torus
		brass.addTorus(side*(hpw-0.13), 1.42, 0.14, 0.052, 0.010, 12, 6, 1)
	}
	// Top scalloped velvet valance.
	for i := -3; i <= 3; i++ {
		vx := float64(i) * 0.11
		velvet.addSphere(vx, caseY1-0.06, hpd-0.09, 0.07, 0.055, 0.035, 8, 10)
	}

	// Interior velvet-draped fortune table (y: 1.00 .. 1.18).
	velvet.addBox(-0.34, caseY0, -0.06, 0.34, 1.17, 0.30)
	brass.addBox(-0.345, 1.155, -0.065, 0.345, 1.175, 0.305)

	// 6. Stylized turbaned mystic bust automaton (seated behind table).
	myZ := -0.10
	// Draped shoulders & torso.
	velvet.addCylinder(0, 1.02, 1.44, myZ, 0.21, 0.17, 14, true, true)
	velvet.addSphere(0, 1.43, myZ, 0.22, 0.09, 0.13, 10, 14)
	// Gold shoulder epaulets & chest brooch.
	brass.addSphere(-0.18, 1.44, myZ+0.02, 0.065, 0.032, 0.065, 8, 10)
	brass.addSphere(0.18, 1.44, myZ+0.02, 0.065, 0.032, 0.065, 8, 10)
	brass.addTorus(0, 1.38, myZ+0.14, 0.038, 0.010, 12, 6, 2)
	crystal.addSphere(0, 1.38, myZ+0.145, 0.022, 0.026, 0.014, 8, 10)

	// Neck & sculpted mystic head.
	skin.addCylinder(0, 1.46, 1.54, myZ+0.01, 0.052, 0.048, 10, true, true)
	skin.addSphere(0, 1.61, myZ+0.02, 0.088, 0.105, 0.095, 12, 16)
	// Nose bridge & stylized mustache/beard.
	skin.addRotatedBox(0, 1.60, myZ+0.115, 0.022, 0.042, 0.026, -0.2, 0, 0)
	trim.addSphere(0, 1.535, myZ+0.085, 0.062, 0.052, 0.048, 8, 12) // beard
	trim.addRotatedBox(-0.028, 1.568, myZ+0.112, 0.052, 0.016, 0.018, 0, 0, -0.22)
	trim.addRotatedBox(0.028, 1.568, myZ+0.112, 0.052, 0.016, 0.018, 0, 0, 0.22)

	// Ornate wrapped velvet turban with brass crest & jewel.
	velvet.addTorus(0, 1.685, myZ+0.02, 0.088, 0.042, 16, 10, 1)
	velvet.addSphere(0, 1.72, myZ+0.01, 0.108, 0.068, 0.105, 10, 14)
	brass.addTorus(0, 1.70, myZ+0.02, 0.105, 0.010, 16, 6, 1)
	brass.addRotatedBox(0, 1.73, myZ+0.115, 0.036, 0.058, 0.018, -0.15, 0, 0)
	crystal.addSphere(0, 1.725, myZ+0.125, 0.016, 0.022, 0.012, 8, 10)
	// Turban feather plume.
	paper.addCylinderBetween(0, 1.76, myZ+0.10, 0, 1.84, myZ+0.07, 0.016, 0.004, 8, true)

	// Articulated arms & hands hovering over the crystal ball.
	ballY, ballZ := 1.31, 0.14
	for _, side := range []float64{-1, 1} {
		shX, shY, shZ := side*0.19, 1.41, myZ+0.02
		elX, elY, elZ := side*0.23, 1.30, 0.04
		wrX, wrY, wrZ := side*0.135, ballY+0.065, ballZ-0.01
		// Sleeved upper arm & forearm.
		velvet.addCylinderBetween(shX, shY, shZ, elX, elY, elZ, 0.046, 0.040, 10, true)
		velvet.addCylinderBetween(elX, elY, elZ, wrX, wrY, wrZ, 0.038, 0.032, 10, true)
		// Gold cuff bracelet.
		brass.addCylinderBetween(wrX-side*0.01, wrY, wrZ-0.01, wrX, wrY, wrZ, 0.034, 0.034, 10, true)
		// Outstretched palm & splayed fingers hovering over the crystal ball.
		palmX, palmY, palmZ := side*0.11, ballY+0.055, ballZ+0.025
		skin.addRotatedBox(palmX, palmY, palmZ, 0.052, 0.018, 0.062, 0.25, -side*0.35, -side*0.30)
		for f := -1; f <= 1; f++ {
			fx := palmX - side*0.025
			fy := palmY - 0.012
			fz := palmZ + 0.032 + float64(f)*0.018
			skin.addCylinderBetween(palmX, palmY, palmZ+float64(f)*0.012, fx, fy, fz, 0.007, 0.005, 6, true)
		}
	}

	// 7. Glowing crystal ball on ornate gilded brass claw pedestal.
	brass.addCylinder(0, 1.175, 1.21, ballZ, 0.078, 0.056, 14, true, true)
	brass.addTorus(0, 1.225, ballZ, 0.054, 0.010, 14, 6, 1)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		brass.addCylinderBetween(0.048*ca, 1.21, ballZ+0.048*sa, 0.088*ca, 1.275, ballZ+0.088*sa, 0.010, 0.007, 6, true)
	}
	crystal.addSphere(0, ballY, ballZ, 0.095, 0.095, 0.095, 16, 22)

	// 8. Ornate scalloped crown marquee & carnival light bulbs (y: 1.88 .. 2.24).
	// Layered cornice molding.
	wood.addBox(-hw-0.02, 1.88, -hd-0.02, hw+0.02, 1.94, hd+0.02)
	brass.addBox(-hw-0.03, 1.935, -hd-0.03, hw+0.03, 1.958, hd+0.03)
	trim.addBox(-hw-0.04, 1.958, -hd-0.04, hw+0.04, 2.00, hd+0.04)

	// Scalloped arched theatrical marquee crestboard along the front.
	crestZ0, crestZ1 := hd-0.10, hd-0.01
	wood.addBox(-hw+0.04, 2.00, crestZ0, hw-0.04, 2.13, crestZ1)
	// Central elevated arch crown.
	wood.addCylinderBetween(0, 2.08, crestZ0, 0, 2.08, crestZ1, 0.24, 0.24, 20, true)
	// Scalloped side lobes.
	for _, side := range []float64{-1, 1} {
		wood.addCylinderBetween(side*0.30, 2.08, crestZ0, side*0.30, 2.08, crestZ1, 0.14, 0.14, 14, true)
		brass.addSphere(side*0.44, 2.13, crestZ1, 0.035, 0.035, 0.025, 8, 10)
	}
	// Central embossed marquee plaque.
	paper.addBox(-0.28, 2.025, crestZ1, 0.28, 2.115, crestZ1+0.012)
	brass.addBox(-0.295, 2.018, crestZ1+0.002, 0.295, 2.028, crestZ1+0.016)
	brass.addBox(-0.295, 2.112, crestZ1+0.002, 0.295, 2.122, crestZ1+0.016)
	// Finial orb atop the marquee arch.
	brass.addCylinder(0, 2.20, 2.24, (crestZ0+crestZ1)*0.5, 0.022, 0.008, 10, true, true)
	brass.addSphere(0, 2.225, (crestZ0+crestZ1)*0.5, 0.028, 0.028, 0.028, 8, 12)

	// 11 Carnival marquee light bulbs tracing the front arch & cornice.
	for i := 0; i < 11; i++ {
		t := float64(i)/10.0*2 - 1 // -1..1
		bx := t * (hw - 0.08)
		// Gentle parabolic arch rise over the center.
		by := 2.02 + (1.0-t*t)*0.17
		brass.addCylinderBetween(bx, by, crestZ1-0.005, bx, by, crestZ1+0.014, 0.014, 0.012, 8, true)
		bulb.addSphere(bx, by, crestZ1+0.024, 0.018, 0.018, 0.020, 8, 10)
	}
}

// mftbBuildOmikuji builds a traditional Japanese Shinto shrine omikuji fortune-drawing stand.
// Natural dimensions: width=1.18m, depth=0.68m, height=1.64m.
func mftbBuildOmikuji(b *mftbBuilder) {
	vermilion := b.slots[mftbSlotWood]
	cedar := b.slots[mftbSlotWoodAccent]
	brass := b.slots[mftbSlotBrass]
	cord := b.slots[mftbSlotFabric]
	paper := b.slots[mftbSlotParchment]
	bamboo := b.slots[mftbSlotAccent]
	lantern := b.slots[mftbSlotCrystal]
	bulb := b.slots[mftbSlotBulb]

	w, d := 1.18, 0.68
	hw, hd := w*0.5, d*0.5

	// 1. Sturdy wooden base skids & raised feet (y: 0.00 .. 0.12).
	for _, sx := range []float64{-hw + 0.12, hw - 0.12} {
		cedar.addBox(sx-0.045, 0.0, -hd+0.04, sx+0.045, 0.08, hd-0.04)
		vermilion.addBox(sx-0.052, 0.075, -hd+0.03, sx+0.052, 0.11, hd-0.03)
	}
	cedar.addBox(-hw+0.08, 0.08, -hd+0.06, hw-0.08, 0.12, hd-0.06)

	// 2. Lacquered vermilion & cedar multi-drawer cabinet body (y: 0.12 .. 0.90).
	cabW, cabD := w*0.92, d*0.86
	hcw, hcd := cabW*0.5, cabD*0.5
	// Outer vermilion frame sides, back, top & bottom rails.
	vermilion.addBox(-hcw, 0.12, -hcd, -hcw+0.05, 0.90, hcd)
	vermilion.addBox(hcw-0.05, 0.12, -hcd, hcw, 0.90, hcd)
	vermilion.addBox(-hcw, 0.12, -hcd, hcw, 0.90, -hcd+0.045)
	vermilion.addBox(-hcw, 0.12, -hcd, hcw, 0.165, hcd)
	vermilion.addBox(-hcw, 0.855, -hcd, hcw, 0.90, hcd)

	// Brass corner bracket plates on vermilion cabinet.
	for _, sx := range []float64{-hcw, hcw - 0.04} {
		for _, sy := range []float64{0.12, 0.86} {
			brass.addBox(sx-0.004, sy, hcd-0.01, sx+0.044, sy+0.04, hcd+0.008)
		}
	}

	// 4x4 (16) numbered cedar fortune-slip drawers (hikidashi) with brass pulls.
	cols, rows := 4, 4
	innerW := cabW - 0.12
	innerH := 0.855 - 0.165 - 0.02
	cellW := innerW / float64(cols)
	cellH := innerH / float64(rows)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			dx0 := -innerW*0.5 + float64(c)*cellW + 0.008
			dx1 := dx0 + cellW - 0.016
			dy0 := 0.175 + float64(r)*cellH + 0.008
			dy1 := dy0 + cellH - 0.016
			// Slight deterministic pull-out on 2 drawers for lived-in realism.
			pull := 0.0
			if b.rng.float64() < 0.16 {
				pull = b.rng.rangeF(0.018, 0.055)
			}
			// Drawer box
			cedar.addBox(dx0, dy0, -hcd+0.06, dx1, dy1, hcd+0.012+pull)
			// White paper number label pasted on drawer face.
			midX := (dx0 + dx1) * 0.5
			midY := (dy0 + dy1) * 0.5
			paper.addBox(midX-0.022, midY+0.010, hcd+0.012+pull, midX+0.022, dy1-0.014, hcd+0.015+pull)
			// Miniature brass ring pull.
			brass.addSphere(midX, midY-0.020, hcd+0.018+pull, 0.010, 0.010, 0.008, 6, 8)
			brass.addTorus(midX, midY-0.032, hcd+0.020+pull, 0.014, 0.0035, 10, 6, 2)
		}
	}

	// 3. Overhanging natural cedar counter slab (y: 0.90 .. 0.96).
	cedar.addBox(-hw, 0.90, -hd, hw, 0.955, hd)
	vermilion.addBox(-hw-0.01, 0.895, -hd-0.01, hw+0.01, 0.915, hd+0.01)

	// 4. Hexagonal wooden bamboo-stick shaker cylinder (mikuji-zutsu) on left-center counter.
	shakerX, shakerZ := -0.22, 0.06
	shakerY0 := 0.955
	shakerH := 0.28
	cedar.addCylinder(shakerX, shakerY0, shakerY0+shakerH, shakerZ, 0.062, 0.062, 6, true, true)
	// Brass reinforcement bands around the hexagonal cylinder.
	brass.addCylinder(shakerX, shakerY0+0.025, shakerY0+0.042, shakerZ, 0.065, 0.065, 6, true, true)
	brass.addCylinder(shakerX, shakerY0+shakerH-0.042, shakerY0+shakerH-0.025, shakerZ, 0.065, 0.065, 6, true, true)
	// Top small aperture collar & protruding bamboo fortune sticks (mikuji-bo).
	brass.addCylinder(shakerX, shakerY0+shakerH, shakerY0+shakerH+0.012, shakerZ, 0.018, 0.018, 8, false, true)
	for i := 0; i < 4; i++ {
		ang := float64(i)*1.57 + b.rng.rangeF(-0.3, 0.3)
		tilt := b.rng.rangeF(0.015, 0.042)
		stickTopY := shakerY0 + shakerH + b.rng.rangeF(0.055, 0.115)
		bamboo.addCylinderBetween(
			shakerX, shakerY0+shakerH-0.01, shakerZ,
			shakerX+tilt*math.Cos(ang), stickTopY, shakerZ+tilt*math.Sin(ang),
			0.004, 0.0035, 6, true,
		)
	}
	// Second resting shaker lying slightly angled on the counter.
	cedar.addCylinderBetween(-0.44, 1.005, 0.12, -0.36, 1.005, -0.10, 0.048, 0.048, 6, true)

	// 5. Slotted wooden coin-offering box (saisen-bako) on right side of counter.
	boxX0, boxX1 := 0.18, 0.48
	boxZ0, boxZ1 := -0.12, 0.18
	cedar.addBox(boxX0, 0.955, boxZ0, boxX1, 1.13, boxZ1)
	vermilion.addBox(boxX0-0.01, 1.11, boxZ0-0.01, boxX1+0.01, 1.145, boxZ1+0.01)
	// Slotted offering grille bars across top.
	for i := 0; i < 4; i++ {
		bz := boxZ0 + 0.04 + float64(i)*0.07
		cedar.addRotatedBox((boxX0+boxX1)*0.5, 1.148, bz, boxX1-boxX0-0.02, 0.018, 0.022, 0.35, 0, 0)
	}
	// Brass offering plaque on front of coin box.
	brass.addBox((boxX0+boxX1)*0.5-0.055, 1.01, boxZ1, (boxX0+boxX1)*0.5+0.055, 1.075, boxZ1+0.010)

	// 6. Vermilion shrine posts, hanging paper fortune-slip rack (omikuji-musubi) & gabled eave roof (y: 0.955 .. 1.64).
	postZ := -hd + 0.10
	for _, px := range []float64{-hw + 0.09, hw - 0.09} {
		vermilion.addBox(px-0.032, 0.955, postZ-0.032, px+0.032, 1.54, postZ+0.032)
		brass.addBox(px-0.036, 0.955, postZ-0.036, px+0.036, 0.99, postZ+0.036)
		brass.addBox(px-0.036, 1.48, postZ-0.036, px+0.036, 1.51, postZ+0.036)
	}
	// Upper vermilion torii-inspired lintel beam (kasagi).
	vermilion.addBox(-hw-0.06, 1.50, postZ-0.045, hw+0.06, 1.56, postZ+0.045)
	// Pitched traditional gabled cedar mini-roof canopy.
	cedar.addRotatedBox(0, 1.59, postZ+0.075, w+0.16, 0.028, 0.24, 0.28, 0, 0)
	cedar.addRotatedBox(0, 1.59, postZ-0.075, w+0.16, 0.028, 0.24, -0.28, 0, 0)
	vermilion.addBox(-hw-0.09, 1.615, postZ-0.028, hw+0.09, 1.64, postZ+0.028)

	// Horizontal taut cords & rows of tied white parchment fortune slips (omikuji).
	cordRows := []float64{1.22, 1.38}
	for _, cy := range cordRows {
		cord.addCylinderBetween(-hw+0.10, cy, postZ, hw-0.10, cy, postZ, 0.006, 0.006, 8, true)
		slips := 14
		for i := 0; i < slips; i++ {
			t := float64(i)/float64(slips-1)*2 - 1
			sx := t * (hw - 0.18)
			swayZ := b.rng.rangeF(-0.14, 0.14)
			swayX := b.rng.rangeF(-0.18, 0.18)
			slipH := b.rng.rangeF(0.085, 0.115)
			// Folded hanging paper slip tied over the cord.
			paper.addRotatedBox(sx, cy-slipH*0.48, postZ+0.006, 0.026, slipH, 0.004, swayX, 0, swayZ)
			paper.addRotatedBox(sx+0.004, cy-slipH*0.46, postZ-0.006, 0.024, slipH*0.92, 0.004, -swayX, 0, swayZ)
		}
	}

	// Pair of small glowing Shinto paper lanterns (chochin) hanging under the outer eaves.
	for _, side := range []float64{-1, 1} {
		lx := side * (hw - 0.02)
		lz := postZ + 0.12
		cord.addCylinder(lx, 1.46, 1.53, lz, 0.005, 0.005, 6, true, true)
		vermilion.addCylinder(lx, 1.445, 1.465, lz, 0.032, 0.028, 10, true, true)
		lantern.addSphere(lx, 1.385, lz, 0.048, 0.068, 0.048, 10, 14)
		vermilion.addCylinder(lx, 1.305, 1.325, lz, 0.028, 0.032, 10, true, true)
		bulb.addSphere(lx, 1.385, lz, 0.018, 0.018, 0.018, 6, 8)
	}
}

// mftbBuildOracle builds a steampunk brass-and-glass mechanical tarot & astrological clockwork oracle cabinet.
// Natural dimensions: width=1.10m, depth=0.88m, height=2.30m.
func mftbBuildOracle(b *mftbBuilder) {
	wood := b.slots[mftbSlotWood]
	iron := b.slots[mftbSlotWoodAccent]
	brass := b.slots[mftbSlotBrass]
	velvet := b.slots[mftbSlotFabric]
	glass := b.slots[mftbSlotGlass]
	paper := b.slots[mftbSlotParchment]
	copper := b.slots[mftbSlotAccent]
	crystal := b.slots[mftbSlotCrystal]
	bulb := b.slots[mftbSlotBulb]

	w, d := 1.10, 0.88
	hw, hd := w*0.5, d*0.5

	// 1. Heavy riveted Victorian pedestal base (y: 0.00 .. 0.96).
	iron.addBox(-hw, 0.0, -hd, hw, 0.09, hd)
	brass.addBox(-hw+0.02, 0.09, -hd+0.02, hw-0.02, 0.13, hd-0.02)
	pedW, pedD := w*0.90, d*0.88
	hpw, hpd := pedW*0.5, pedD*0.5
	wood.addBox(-hpw, 0.13, -hpd, hpw, 0.92, hpd)

	// Riveted iron corner struts & brass bolts on pedestal.
	for _, sx := range []float64{-hpw, hpw - 0.05} {
		for _, sz := range []float64{-hpd, hpd - 0.05} {
			iron.addBox(sx-0.008, 0.13, sz-0.008, sx+0.058, 0.92, sz+0.058)
		}
	}
	for i := 0; i < 5; i++ {
		ry := 0.22 + float64(i)*0.15
		brass.addSphere(-hpw+0.025, ry, hpd+0.012, 0.012, 0.012, 0.008, 6, 8)
		brass.addSphere(hpw-0.025, ry, hpd+0.012, 0.012, 0.012, 0.008, 6, 8)
	}

	// Front pressure gauge dial & tarot card dispensing chute.
	brass.addCylinderBetween(-0.22, 0.72, hpd, -0.22, 0.72, hpd+0.032, 0.085, 0.082, 16, true)
	paper.addCylinderBetween(-0.22, 0.72, hpd+0.032, -0.22, 0.72, hpd+0.038, 0.068, 0.068, 16, true)
	needleAng := b.rng.rangeF(-1.1, 1.1)
	iron.addRotatedBox(-0.22+0.02*math.Cos(needleAng), 0.72+0.02*math.Sin(needleAng), hpd+0.044, 0.052, 0.007, 0.006, 0, 0, needleAng)

	// Brass tarot delivery slot + protruding tarot cards.
	brass.addBox(0.02, 0.64, hpd, 0.34, 0.80, hpd+0.024)
	iron.addBox(0.06, 0.70, hpd+0.024, 0.30, 0.74, hpd+0.034)
	brass.addRotatedBox(0.18, 0.65, hpd+0.062, 0.28, 0.016, 0.095, 0.30, 0, 0)
	paper.addRotatedBox(0.14, 0.68, hpd+0.065, 0.068, 0.004, 0.115, 0.26, -0.14, 0)
	paper.addRotatedBox(0.22, 0.682, hpd+0.068, 0.068, 0.004, 0.115, 0.26, 0.18, 0)

	// Side brass hand-crank lever (right side of pedestal).
	brass.addCylinderBetween(hpw, 0.66, 0, hpw+0.07, 0.66, 0, 0.024, 0.022, 10, true)
	brass.addCylinderBetween(hpw+0.06, 0.66, 0, hpw+0.06, 0.50, 0.06, 0.014, 0.012, 8, true)
	wood.addCylinderBetween(hpw+0.06, 0.50, 0.06, hpw+0.15, 0.50, 0.06, 0.018, 0.016, 10, true)

	// Copper steam conduit pipes on left side of pedestal.
	for _, pz := range []float64{-0.16, 0.16} {
		copper.addCylinder(-hpw-0.035, 0.16, 0.90, pz, 0.022, 0.022, 10, true, true)
		brass.addTorus(-hpw-0.035, 0.38, pz, 0.028, 0.008, 10, 6, 1)
		brass.addTorus(-hpw-0.035, 0.70, pz, 0.028, 0.008, 10, 6, 1)
	}

	// Counter brass deck (y: 0.92 .. 0.98).
	iron.addBox(-hw-0.01, 0.92, -hd-0.01, hw+0.01, 0.96, hd+0.01)
	brass.addBox(-hw-0.015, 0.955, -hd-0.015, hw+0.015, 0.98, hd+0.015)

	// 2. Upper brass-ribbed glass showcase & clockwork backplate (y: 0.98 .. 1.88).
	caseY0, caseY1 := 0.98, 1.88
	// Solid walnut & iron back bulkhead.
	wood.addBox(-hpw, caseY0, -hpd, hpw, caseY1, -hpd+0.06)
	velvet.addBox(-hpw+0.06, caseY0+0.02, -hpd+0.06, hpw-0.06, caseY1-0.02, -hpd+0.085)

	// Four riveted brass corner ribs.
	ribX, ribZ := hpw-0.03, hpd-0.03
	for _, sx := range []float64{-ribX, ribX} {
		for _, sz := range []float64{-ribZ, ribZ} {
			brass.addCylinder(sx, caseY0, caseY1, sz, 0.034, 0.034, 12, true, true)
		}
	}
	// Clear display glass panes (front, left, right).
	glassT := 0.008
	glass.addBox(-ribX+0.025, caseY0+0.02, hpd-0.03-glassT, ribX-0.025, caseY1-0.02, hpd-0.03)
	glass.addBox(-hpw+0.03, caseY0+0.02, -ribZ+0.025, -hpw+0.03+glassT, caseY1-0.02, ribZ-0.025)
	glass.addBox(hpw-0.03-glassT, caseY0+0.02, -ribZ+0.025, hpw-0.03, caseY1-0.02, ribZ-0.025)

	// 3. Rotating brass zodiac astrolabe dial & interlocking clockwork gears.
	dialY, dialZ := 1.46, -hpd+0.13
	dialRot := b.rng.rangeF(0, math.Pi*2)
	brass.addTorus(0, dialY, dialZ, 0.30, 0.022, 24, 8, 2)
	brass.addTorus(0, dialY, dialZ, 0.21, 0.014, 20, 8, 2)
	// 12 radial zodiac spokes & rim markers.
	for i := 0; i < 12; i++ {
		ang := dialRot + float64(i)*math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		brass.addCylinderBetween(0.06*ca, dialY+0.06*sa, dialZ, 0.29*ca, dialY+0.29*sa, dialZ, 0.007, 0.006, 6, true)
		bulb.addSphere(0.255*ca, dialY+0.255*sa, dialZ+0.016, 0.012, 0.012, 0.010, 6, 8)
	}
	// Three interlocking toothed clockwork gears flanking the zodiac wheel.
	brass.addGear(-0.24, 1.18, dialZ+0.02, 0.085, 0.112, 0.024, 14, dialRot*1.3)
	copper.addGear(0.24, 1.19, dialZ+0.02, 0.075, 0.098, 0.024, 12, -dialRot*1.5)
	brass.addGear(0.22, 1.72, dialZ+0.01, 0.062, 0.082, 0.022, 10, dialRot*1.8)

	// 4. Central glowing emerald oracle crystal suspended in brass armillary gimbal rings.
	crysY, crysZ := 1.38, 0.08
	// Stepped brass emitter plinth on showcase floor.
	brass.addCylinder(0, caseY0, 1.07, crysZ, 0.15, 0.10, 16, true, true)
	copper.addCylinder(0, 1.07, 1.12, crysZ, 0.085, 0.055, 12, true, true)
	// Vertical brass cradle arc posts.
	brass.addCylinderBetween(-0.17, 1.06, crysZ, -0.17, crysY, crysZ, 0.012, 0.010, 8, true)
	brass.addCylinderBetween(0.17, 1.06, crysZ, 0.17, crysY, crysZ, 0.012, 0.010, 8, true)
	// Concentric armillary gimbal rings around the emerald crystal.
	brass.addTorus(0, crysY, crysZ, 0.165, 0.011, 20, 8, 2)
	brass.addTorus(0, crysY, crysZ, 0.140, 0.009, 20, 8, 0)
	copper.addTorus(0, crysY, crysZ, 0.118, 0.008, 18, 8, 1)
	// Faceted hexagonal glowing emerald crystal.
	crystal.addHexCrystal(0, crysY, crysZ, 0.058, 0.125, 0.062)

	// 5. Ribbed Victorian brass cupola dome, indicator lamps & lightning finial spire (y: 1.88 .. 2.30).
	iron.addBox(-hw-0.02, 1.88, -hd-0.02, hw+0.02, 1.94, hd+0.02)
	brass.addBox(-hw-0.03, 1.935, -hd-0.03, hw+0.03, 1.96, hd+0.03)

	// Ribbed brass dome cupola.
	copper.addSphere(0, 1.96, 0, 0.36, 0.18, 0.32, 12, 18)
	brass.addTorus(0, 1.97, 0, 0.36, 0.016, 20, 8, 1)
	// Spire finial atop dome.
	brass.addCylinder(0, 2.13, 2.26, 0, 0.028, 0.008, 10, true, true)
	brass.addSphere(0, 2.20, 0, 0.038, 0.038, 0.038, 8, 12)
	crystal.addSphere(0, 2.28, 0, 0.022, 0.022, 0.022, 8, 10)

	// Four corner brass crown indicator lamps.
	for _, sx := range []float64{-hw + 0.06, hw - 0.06} {
		for _, sz := range []float64{-hd + 0.06, hd - 0.06} {
			brass.addCylinder(sx, 1.96, 2.02, sz, 0.026, 0.020, 10, true, true)
			bulb.addSphere(sx, 2.045, sz, 0.024, 0.030, 0.024, 8, 10)
		}
	}
}

func mftbMaterials(style string, lit bool) [mftbSlotCount]scenemodel.Material {
	var mats [mftbSlotCount]scenemodel.Material

	switch style {
	case "omikuji":
		mats[mftbSlotWood] = scenemodel.Material{
			Name:      "fortune_vermilion_lacquer",
			BaseColor: math3d.Vec4{X: 0.64, Y: 0.12, Z: 0.07, W: 1},
			Roughness: 0.28,
			Metallic:  0.04,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[mftbSlotWoodAccent] = scenemodel.Material{
			Name:      "fortune_hinoki_cedar",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.56, Z: 0.36, W: 1},
			Roughness: 0.62,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[mftbSlotBrass] = scenemodel.Material{
			Name:      "fortune_shrine_brass",
			BaseColor: math3d.Vec4{X: 0.74, Y: 0.57, Z: 0.24, W: 1},
			Roughness: 0.34,
			Metallic:  0.84,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[mftbSlotFabric] = scenemodel.Material{
			Name:      "fortune_shrine_cord",
			BaseColor: math3d.Vec4{X: 0.52, Y: 0.10, Z: 0.14, W: 1},
			Roughness: 0.82,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[mftbSlotParchment] = scenemodel.Material{
			Name:      "fortune_omikuji_paper",
			BaseColor: math3d.Vec4{X: 0.95, Y: 0.92, Z: 0.84, W: 1},
			Roughness: 0.76,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[mftbSlotAccent] = scenemodel.Material{
			Name:      "fortune_bamboo_sticks",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.68, Z: 0.40, W: 1},
			Roughness: 0.54,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		if lit {
			mats[mftbSlotCrystal] = scenemodel.Material{
				Name:      "fortune_shrine_lantern",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.90, Z: 0.72, W: 1},
				Emissive:  math3d.Vec3{X: 0.92, Y: 0.64, Z: 0.26},
				Roughness: 0.42,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
			mats[mftbSlotBulb] = scenemodel.Material{
				Name:      "fortune_lantern_core",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.94, Z: 0.74, W: 1},
				Emissive:  math3d.Vec3{X: 1.0, Y: 0.80, Z: 0.36},
				Roughness: 0.18,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
		} else {
			mats[mftbSlotCrystal] = scenemodel.Material{
				Name:      "fortune_shrine_lantern",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.78, Z: 0.70, W: 1},
				Roughness: 0.65,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
			mats[mftbSlotBulb] = scenemodel.Material{
				Name:      "fortune_lantern_core",
				BaseColor: math3d.Vec4{X: 0.64, Y: 0.62, Z: 0.56, W: 1},
				Roughness: 0.45,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
		}

	case "oracle":
		mats[mftbSlotWood] = scenemodel.Material{
			Name:      "fortune_smoked_walnut",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.11, Z: 0.08, W: 1},
			Roughness: 0.40,
			Metallic:  0.06,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[mftbSlotWoodAccent] = scenemodel.Material{
			Name:      "fortune_cast_iron",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.17, W: 1},
			Roughness: 0.44,
			Metallic:  0.74,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[mftbSlotBrass] = scenemodel.Material{
			Name:      "fortune_clockwork_brass",
			BaseColor: math3d.Vec4{X: 0.82, Y: 0.61, Z: 0.24, W: 1},
			Roughness: 0.24,
			Metallic:  0.90,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[mftbSlotFabric] = scenemodel.Material{
			Name:      "fortune_burgundy_velvet",
			BaseColor: math3d.Vec4{X: 0.32, Y: 0.06, Z: 0.14, W: 1},
			Roughness: 0.84,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[mftbSlotParchment] = scenemodel.Material{
			Name:      "fortune_tarot_parchment",
			BaseColor: math3d.Vec4{X: 0.90, Y: 0.84, Z: 0.70, W: 1},
			Roughness: 0.74,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[mftbSlotAccent] = scenemodel.Material{
			Name:      "fortune_burnished_copper",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.36, Z: 0.22, W: 1},
			Roughness: 0.30,
			Metallic:  0.86,
			AlphaMode: render3d.AlphaOpaque,
		}
		if lit {
			mats[mftbSlotCrystal] = scenemodel.Material{
				Name:      "fortune_emerald_crystal",
				BaseColor: math3d.Vec4{X: 0.20, Y: 0.92, Z: 0.54, W: 1},
				Emissive:  math3d.Vec3{X: 0.14, Y: 0.88, Z: 0.44},
				Roughness: 0.10,
				Metallic:  0.05,
				AlphaMode: render3d.AlphaOpaque,
			}
			mats[mftbSlotBulb] = scenemodel.Material{
				Name:      "fortune_oracle_bulbs",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.90, Z: 0.62, W: 1},
				Emissive:  math3d.Vec3{X: 0.96, Y: 0.74, Z: 0.26},
				Roughness: 0.16,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
		} else {
			mats[mftbSlotCrystal] = scenemodel.Material{
				Name:      "fortune_emerald_crystal",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.42, Z: 0.28, W: 1},
				Roughness: 0.18,
				Metallic:  0.05,
				AlphaMode: render3d.AlphaOpaque,
			}
			mats[mftbSlotBulb] = scenemodel.Material{
				Name:      "fortune_oracle_bulbs",
				BaseColor: math3d.Vec4{X: 0.62, Y: 0.60, Z: 0.54, W: 1},
				Roughness: 0.35,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
		}

	default: // automaton
		mats[mftbSlotWood] = scenemodel.Material{
			Name:      "fortune_carved_mahogany",
			BaseColor: math3d.Vec4{X: 0.25, Y: 0.08, Z: 0.05, W: 1},
			Roughness: 0.34,
			Metallic:  0.02,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[mftbSlotWoodAccent] = scenemodel.Material{
			Name:      "fortune_espresso_trim",
			BaseColor: math3d.Vec4{X: 0.11, Y: 0.05, Z: 0.03, W: 1},
			Roughness: 0.48,
			Metallic:  0.02,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[mftbSlotBrass] = scenemodel.Material{
			Name:      "fortune_gilded_brass",
			BaseColor: math3d.Vec4{X: 0.85, Y: 0.66, Z: 0.22, W: 1},
			Roughness: 0.24,
			Metallic:  0.88,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[mftbSlotFabric] = scenemodel.Material{
			Name:      "fortune_crimson_velvet",
			BaseColor: math3d.Vec4{X: 0.50, Y: 0.05, Z: 0.08, W: 1},
			Roughness: 0.86,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[mftbSlotParchment] = scenemodel.Material{
			Name:      "fortune_card_parchment",
			BaseColor: math3d.Vec4{X: 0.93, Y: 0.87, Z: 0.72, W: 1},
			Roughness: 0.76,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[mftbSlotAccent] = scenemodel.Material{
			Name:      "fortune_automaton_porcelain",
			BaseColor: math3d.Vec4{X: 0.82, Y: 0.66, Z: 0.52, W: 1},
			Roughness: 0.44,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		if lit {
			mats[mftbSlotCrystal] = scenemodel.Material{
				Name:      "fortune_crystal_ball",
				BaseColor: math3d.Vec4{X: 0.62, Y: 0.88, Z: 1.0, W: 1},
				Emissive:  math3d.Vec3{X: 0.44, Y: 0.78, Z: 1.0},
				Roughness: 0.08,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
			mats[mftbSlotBulb] = scenemodel.Material{
				Name:      "fortune_marquee_bulbs",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.93, Z: 0.68, W: 1},
				Emissive:  math3d.Vec3{X: 1.0, Y: 0.76, Z: 0.28},
				Roughness: 0.16,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
		} else {
			mats[mftbSlotCrystal] = scenemodel.Material{
				Name:      "fortune_crystal_ball",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.76, Z: 0.82, W: 1},
				Roughness: 0.14,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
			mats[mftbSlotBulb] = scenemodel.Material{
				Name:      "fortune_marquee_bulbs",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.66, Z: 0.60, W: 1},
				Roughness: 0.36,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
		}
	}

	// Shared clear display glass material.
	mats[mftbSlotGlass] = scenemodel.Material{
		Name:        "fortune_display_glass",
		BaseColor:   math3d.Vec4{X: 0.84, Y: 0.93, Z: 0.96, W: 0.28},
		Roughness:   0.06,
		Metallic:    0.0,
		IOR:         1.52,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	return mats
}

func mftbBuildScene(opts mftbOptions) (*scenemodel.Built, mftbReport, error) {
	defW, defD, defH := mftbDefaultDims(opts.Style)
	targetW := opts.Width
	if targetW == 0 {
		targetW = defW
	}
	targetD := opts.Depth
	if targetD == 0 {
		targetD = defD
	}
	targetH := opts.Height
	if targetH == 0 {
		targetH = defH
	}

	b := mftbNewBuilder(opts.Seed)
	switch opts.Style {
	case "omikuji":
		mftbBuildOmikuji(b)
	case "oracle":
		mftbBuildOracle(b)
	default:
		mftbBuildAutomaton(b)
	}

	// Scale to requested dimensions (if different from style defaults) with inverse-transpose normal transform.
	sx := targetW / defW
	sy := targetH / defH
	sz := targetD / defD
	if math.Abs(sx-1) > 1e-6 || math.Abs(sy-1) > 1e-6 || math.Abs(sz-1) > 1e-6 {
		for _, sub := range b.slots {
			for i := range sub.positions {
				sub.positions[i].X = float32(float64(sub.positions[i].X) * sx)
				sub.positions[i].Y = float32(float64(sub.positions[i].Y) * sy)
				sub.positions[i].Z = float32(float64(sub.positions[i].Z) * sz)
				nx, ny, nz := mftbNormalize3(
					float64(sub.normals[i].X)/sx,
					float64(sub.normals[i].Y)/sy,
					float64(sub.normals[i].Z)/sz,
				)
				sub.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			}
		}
	}

	// Ground mesh so minimum Y is exactly 0.
	minY := math.Inf(1)
	for _, sub := range b.slots {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shiftY := float32(minY)
		for _, sub := range b.slots {
			for i := range sub.positions {
				sub.positions[i].Y -= shiftY
			}
		}
	}

	slotSpecs := mftbMaterials(opts.Style, opts.Lit)
	parts := make([]scenemodel.Part, 0, mftbSlotCount)
	matNames := make([]string, 0, mftbSlotCount)
	for s := mftbSlot(0); s < mftbSlotCount; s++ {
		sub := b.slots[s]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := slotSpecs[s]
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("fortune_box")
	if err := root.AddChild(node); err != nil {
		return nil, mftbReport{}, fmt.Errorf("gen mesh fortunebox: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"fortune_box": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "fortune_box",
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

	rep := mftbReport{
		Style:     opts.Style,
		Width:     math.Round(targetW*1e4) / 1e4,
		Depth:     math.Round(targetD*1e4) / 1e4,
		Height:    math.Round(targetH*1e4) / 1e4,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mftbCleanVec3(bMin),
		BoundsMax: mftbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mftbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}

func mftbWriteGLB(outPath string, opts mftbOptions) (mftbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mftbReport{}, errors.New("gen mesh fortunebox: output path is required")
	}

	built, rep, err := mftbBuildScene(opts)
	if err != nil {
		return mftbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mftbReport{}, fmt.Errorf("gen mesh fortunebox: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mftbReport{}, fmt.Errorf("gen mesh fortunebox: mkdir: %w", err)
	}
	if err := mftbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mftbReport{}, fmt.Errorf("gen mesh fortunebox: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mftbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshfortunebox-*.tmp")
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
