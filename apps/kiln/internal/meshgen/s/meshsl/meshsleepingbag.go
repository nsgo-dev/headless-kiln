package meshsl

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

var MeshsleepingbagCommand = &clikit.Command{
	Name:    "meshsleepingbag",
	Summary: "Generate procedural survival sleeping bag and bedroll GLBs (mummy, rectangular, rolled, cot, frontier, shelter)",
	Define:  mslbDefine,
}

const (
	mslbDefaultPreset = "mummy"
	mslbDefaultScale  = 1.0
	mslbDefaultSeed   = int64(1)
)

type mslbOptions struct {
	Preset string
	Scale  float64
	Pad    bool
	Pillow bool
	Open   bool
	Color  string
	Seed   int64
}

type mslbReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Pad       bool       `json:"pad"`
	Pillow    bool       `json:"pillow"`
	Open      bool       `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mslbResult struct {
	clikit.Result
	mslbReport
}

func mslbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		pad     bool
		pillow  bool
		open    bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mslbDefaultPreset, "sleeping bag `style`: mummy, rectangular, rolled, cot, frontier, or shelter")
	fs.Float64Var(&scale, "scale", mslbDefaultScale, "uniform mesh `scale` factor (> 0)")
	fs.BoolVar(&pad, "pad", true, "include foam sleeping pad or tarp beneath")
	fs.BoolVar(&pillow, "pillow", true, "include camp pillow or frontier pillow log")
	clikit.OpenSwitchVar(fs, &open, "open", true, "open `fraction`, 0 or 1: fold back top flap revealing inner lining")
	fs.StringVar(&color, "color", "", "outer shell `color`: orange, olive, blue, red, tan, or plaid (empty uses style default)")
	fs.Int64Var(&seed, "seed", mslbDefaultSeed, "deterministic PRNG `seed` for baffle and fold variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sleepingbag takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sleepingbag needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "mummy", "rectangular", "rolled", "cot", "frontier", "shelter":
		default:
			return clikit.Usagef("-style must be mummy, rectangular, rolled, cot, frontier, or shelter, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" {
			switch color {
			case "orange", "olive", "blue", "red", "tan", "plaid":
			default:
				return clikit.Usagef("-color must be orange, olive, blue, red, tan, or plaid, got %q", color)
			}
		}

		opts := mslbOptions{
			Preset: preset,
			Scale:  scale,
			Pad:    pad,
			Pillow: pillow,
			Open:   open,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mslbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mslbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsleepingbag"},
			mslbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, pad=%t, pillow=%t, open=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Pad, rep.Pillow, rep.Open, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mslbVec3 struct {
	x, y, z float64
}

func mslbAdd(a, b mslbVec3) mslbVec3 { return mslbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mslbSub(a, b mslbVec3) mslbVec3 { return mslbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mslbMul(a mslbVec3, s float64) mslbVec3 {
	return mslbVec3{a.x * s, a.y * s, a.z * s}
}
func mslbCross(a, b mslbVec3) mslbVec3 {
	return mslbVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mslbLen(a mslbVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mslbUnit(a mslbVec3) mslbVec3 {
	l := mslbLen(a)
	if l < 1e-12 {
		return mslbVec3{0, 1, 0}
	}
	return mslbVec3{a.x / l, a.y / l, a.z / l}
}
func mslbRotY(v mslbVec3, rad float64) mslbVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mslbVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

type mslbRNG struct {
	state uint64
}

func mslbNewRNG(seed int64) *mslbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mslbRNG{state: s}
}

func (r *mslbRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mslbRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mslbRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mslbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mslbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	n := mslbUnit(mslbVec3{nx, ny, nz})
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mslbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mslbSubmesh) addFlatQuad(a, b, c, d mslbVec3, u0, v0, u1, v1 float64) {
	n := mslbUnit(mslbCross(mslbSub(b, a), mslbSub(c, a)))
	va := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	vb := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	vc := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	vd := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(va, vb, vc)
	m.addTri(va, vc, vd)
}

func (m *mslbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Y top
	m.addFlatQuad(mslbVec3{x0, y1, z1}, mslbVec3{x1, y1, z1}, mslbVec3{x1, y1, z0}, mslbVec3{x0, y1, z0}, 0, 0, 1, 1)
	// -Y bottom
	m.addFlatQuad(mslbVec3{x0, y0, z0}, mslbVec3{x1, y0, z0}, mslbVec3{x1, y0, z1}, mslbVec3{x0, y0, z1}, 0, 0, 1, 1)
	// +Z front
	m.addFlatQuad(mslbVec3{x0, y0, z1}, mslbVec3{x1, y0, z1}, mslbVec3{x1, y1, z1}, mslbVec3{x0, y1, z1}, 0, 0, 1, 1)
	// -Z back
	m.addFlatQuad(mslbVec3{x1, y0, z0}, mslbVec3{x0, y0, z0}, mslbVec3{x0, y1, z0}, mslbVec3{x1, y1, z0}, 0, 0, 1, 1)
	// +X right
	m.addFlatQuad(mslbVec3{x1, y0, z1}, mslbVec3{x1, y0, z0}, mslbVec3{x1, y1, z0}, mslbVec3{x1, y1, z1}, 0, 0, 1, 1)
	// -X left
	m.addFlatQuad(mslbVec3{x0, y0, z0}, mslbVec3{x0, y0, z1}, mslbVec3{x0, y1, z1}, mslbVec3{x0, y1, z0}, 0, 0, 1, 1)
}

func (m *mslbSubmesh) addOrientedBox(p0, p1 mslbVec3, width, height float64) {
	axis := mslbSub(p1, p0)
	if mslbLen(axis) < 1e-7 {
		return
	}
	fwd := mslbUnit(axis)
	upRef := mslbVec3{0, 1, 0}
	if math.Abs(fwd.y) > 0.92 {
		upRef = mslbVec3{1, 0, 0}
	}
	right := mslbUnit(mslbCross(fwd, upRef))
	up := mslbUnit(mslbCross(right, fwd))

	hw := mslbMul(right, width*0.5)
	hh := mslbMul(up, height*0.5)

	c000 := mslbSub(mslbSub(p0, hw), hh)
	c100 := mslbSub(mslbAdd(p0, hw), hh)
	c110 := mslbAdd(mslbAdd(p0, hw), hh)
	c010 := mslbAdd(mslbSub(p0, hw), hh)

	c001 := mslbSub(mslbSub(p1, hw), hh)
	c101 := mslbSub(mslbAdd(p1, hw), hh)
	c111 := mslbAdd(mslbAdd(p1, hw), hh)
	c011 := mslbAdd(mslbSub(p1, hw), hh)

	m.addFlatQuad(c010, c110, c111, c011, 0, 0, 1, 1) // top
	m.addFlatQuad(c001, c101, c100, c000, 0, 0, 1, 1) // bottom
	m.addFlatQuad(c100, c101, c111, c110, 0, 0, 1, 1) // right
	m.addFlatQuad(c001, c000, c010, c011, 0, 0, 1, 1) // left
	m.addFlatQuad(c000, c100, c110, c010, 0, 0, 1, 1) // start cap
	m.addFlatQuad(c101, c001, c011, c111, 0, 0, 1, 1) // end cap
}

func (m *mslbSubmesh) addCylinder(p0, p1 mslbVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mslbSub(p1, p0)
	length := mslbLen(axis)
	if length < 1e-7 || segs < 3 {
		return
	}
	fwd := mslbUnit(axis)
	ref := mslbVec3{0, 1, 0}
	if math.Abs(fwd.y) > 0.92 {
		ref = mslbVec3{1, 0, 0}
	}
	uAxis := mslbUnit(mslbCross(ref, fwd))
	vAxis := mslbUnit(mslbCross(fwd, uAxis))

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	slope := (r0 - r1) / length

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mslbAdd(mslbMul(uAxis, ca), mslbMul(vAxis, sa))
		n := mslbUnit(mslbAdd(radial, mslbMul(fwd, slope)))
		v0 := mslbAdd(p0, mslbMul(radial, r0))
		v1 := mslbAdd(p1, mslbMul(radial, r1))
		ring0[i] = m.addVertex(v0.x, v0.y, v0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = m.addVertex(v1.x, v1.y, v1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring1[i+1], ring1[i])
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mslbMul(fwd, -1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mslbAdd(mslbMul(uAxis, ca), mslbMul(vAxis, sa))
			v := mslbAdd(p0, mslbMul(radial, r0))
			capVerts[i] = m.addVertex(v.x, v.y, v.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i+1], capVerts[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := fwd
		cIdx := m.addVertex(p1.x, p1.y, p1.z, n1.x, n1.y, n1.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mslbAdd(mslbMul(uAxis, ca), mslbMul(vAxis, sa))
			v := mslbAdd(p1, mslbMul(radial, r1))
			capVerts[i] = m.addVertex(v.x, v.y, v.z, n1.x, n1.y, n1.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

func (m *mslbSubmesh) addTorusRing(center, axis mslbVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	fwd := mslbUnit(axis)
	ref := mslbVec3{0, 1, 0}
	if math.Abs(fwd.y) > 0.92 {
		ref = mslbVec3{1, 0, 0}
	}
	uAxis := mslbUnit(mslbCross(ref, fwd))
	vAxis := mslbUnit(mslbCross(fwd, uAxis))

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mslbAdd(mslbMul(uAxis, ct), mslbMul(vAxis, st))
		ringCenter := mslbAdd(center, mslbMul(radDir, majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mslbAdd(mslbMul(radDir, cp), mslbMul(fwd, sp))
			p := mslbAdd(ringCenter, mslbMul(n, minorR))
			grid[i][j] = m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

func (m *mslbSubmesh) addRoundedPillow(cx, cy, cz, sx, sy, sz float64, segU, segV int) {
	rx, ry, rz := sx*0.5, sy*0.5, sz*0.5
	grid := make([][]uint32, segV+1)
	for iv := 0; iv <= segV; iv++ {
		v := float64(iv) / float64(segV)
		phi := (v - 0.5) * math.Pi // -pi/2 .. +pi/2
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[iv] = make([]uint32, segU+1)
		for iu := 0; iu <= segU; iu++ {
			u := float64(iu) / float64(segU)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			// Superellipsoid-like pillow bulge with pinched perimeter seam.
			px := math.Copysign(math.Pow(math.Abs(ct*cp), 0.78), ct*cp) * rx
			pz := math.Copysign(math.Pow(math.Abs(st*cp), 0.78), st*cp) * rz
			py := math.Copysign(math.Pow(math.Abs(sp), 0.85), sp) * ry
			// Slight center dip for natural head impression.
			r2 := (px/rx)*(px/rx) + (pz/rz)*(pz/rz)
			if py > 0 {
				py -= 0.14 * ry * math.Exp(-r2*2.8)
			}
			nx := px / (rx*rx + 1e-6)
			ny := py / (ry*ry + 1e-6)
			nz := pz / (rz*rz + 1e-6)
			grid[iv][iu] = m.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, u, v)
		}
	}
	for iv := 0; iv < segV; iv++ {
		for iu := 0; iu < segU; iu++ {
			a := grid[iv][iu]
			b := grid[iv][iu+1]
			c := grid[iv+1][iu+1]
			d := grid[iv+1][iu]
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

func (m *mslbSubmesh) addLoftedTube(rings [][]mslbVec3, capStart, capEnd bool) {
	if len(rings) < 2 || len(rings[0]) < 3 {
		return
	}
	nRings := len(rings)
	nCols := len(rings[0])
	idxGrid := make([][]uint32, nRings)
	for i := 0; i < nRings; i++ {
		idxGrid[i] = make([]uint32, nCols+1)
		v := float64(i) / float64(nRings-1)
		for j := 0; j <= nCols; j++ {
			jj := j % nCols
			p := rings[i][jj]
			jPrev := (jj + nCols - 1) % nCols
			jNext := (jj + 1) % nCols
			tRing := mslbSub(rings[i][jNext], rings[i][jPrev])
			var tLong mslbVec3
			if i == 0 {
				tLong = mslbSub(rings[1][jj], rings[0][jj])
			} else if i == nRings-1 {
				tLong = mslbSub(rings[nRings-1][jj], rings[nRings-2][jj])
			} else {
				tLong = mslbSub(rings[i+1][jj], rings[i-1][jj])
			}
			n := mslbUnit(mslbCross(tRing, tLong))
			u := float64(j) / float64(nCols)
			idxGrid[i][j] = m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, u, v)
		}
	}
	for i := 0; i < nRings-1; i++ {
		for j := 0; j < nCols; j++ {
			a := idxGrid[i][j]
			b := idxGrid[i][j+1]
			c := idxGrid[i+1][j+1]
			d := idxGrid[i+1][j]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
	if capStart {
		var center mslbVec3
		for _, p := range rings[0] {
			center = mslbAdd(center, p)
		}
		center = mslbMul(center, 1.0/float64(nCols))
		n := mslbUnit(mslbCross(mslbSub(rings[0][1], center), mslbSub(rings[0][0], center)))
		cIdx := m.addVertex(center.x, center.y, center.z, n.x, n.y, n.z, 0.5, 0.5)
		ringV := make([]uint32, nCols+1)
		for j := 0; j <= nCols; j++ {
			p := rings[0][j%nCols]
			ringV[j] = m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, float64(j)/float64(nCols), 0)
		}
		for j := 0; j < nCols; j++ {
			m.addTri(cIdx, ringV[j+1], ringV[j])
		}
	}
	if capEnd {
		last := rings[nRings-1]
		var center mslbVec3
		for _, p := range last {
			center = mslbAdd(center, p)
		}
		center = mslbMul(center, 1.0/float64(nCols))
		n := mslbUnit(mslbCross(mslbSub(last[0], center), mslbSub(last[1], center)))
		cIdx := m.addVertex(center.x, center.y, center.z, n.x, n.y, n.z, 0.5, 0.5)
		ringV := make([]uint32, nCols+1)
		for j := 0; j <= nCols; j++ {
			p := last[j%nCols]
			ringV[j] = m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, float64(j)/float64(nCols), 1)
		}
		for j := 0; j < nCols; j++ {
			m.addTri(cIdx, ringV[j], ringV[j+1])
		}
	}
}

func (m *mslbSubmesh) transform(fn func(mslbVec3) mslbVec3) {
	for i := range m.positions {
		p := m.positions[i]
		q := fn(mslbVec3{float64(p.X), float64(p.Y), float64(p.Z)})
		m.positions[i] = math3d.Vec3{X: float32(q.x), Y: float32(q.y), Z: float32(q.z)}
	}
}

func (m *mslbSubmesh) rotateY(rad float64) {
	if math.Abs(rad) < 1e-9 {
		return
	}
	for i := range m.positions {
		p := m.positions[i]
		q := mslbRotY(mslbVec3{float64(p.X), float64(p.Y), float64(p.Z)}, rad)
		m.positions[i] = math3d.Vec3{X: float32(q.x), Y: float32(q.y), Z: float32(q.z)}
		n := m.normals[i]
		nq := mslbUnit(mslbRotY(mslbVec3{float64(n.X), float64(n.Y), float64(n.Z)}, rad))
		m.normals[i] = math3d.Vec3{X: float32(nq.x), Y: float32(nq.y), Z: float32(nq.z)}
	}
}

type mslbColorRGB [3]float64

type mslbPalette struct {
	shell      mslbColorRGB
	lining     mslbColorRGB
	accent     mslbColorRGB
	pad        mslbColorRGB
	straps     mslbColorRGB
	hardware   mslbColorRGB
	pillow     mslbColorRGB
	glow       mslbColorRGB
	shellRough float32
	padRough   float32
	hwMetal    float32
	hwRough    float32
}

func mslbDefaultColorForPreset(preset string) string {
	switch preset {
	case "mummy":
		return "orange"
	case "rectangular":
		return "plaid"
	case "rolled":
		return "olive"
	case "cot":
		return "olive"
	case "frontier":
		return "tan"
	case "shelter":
		return "red"
	default:
		return "orange"
	}
}

func mslbShellColorsForName(name string) (shell, lining, accent mslbColorRGB) {
	switch name {
	case "orange":
		return mslbColorRGB{0.84, 0.34, 0.10}, mslbColorRGB{0.20, 0.23, 0.28}, mslbColorRGB{0.92, 0.56, 0.16}
	case "olive":
		return mslbColorRGB{0.27, 0.33, 0.20}, mslbColorRGB{0.70, 0.64, 0.50}, mslbColorRGB{0.38, 0.42, 0.28}
	case "blue":
		return mslbColorRGB{0.14, 0.33, 0.58}, mslbColorRGB{0.76, 0.80, 0.86}, mslbColorRGB{0.26, 0.48, 0.72}
	case "red":
		return mslbColorRGB{0.66, 0.15, 0.14}, mslbColorRGB{0.84, 0.78, 0.68}, mslbColorRGB{0.22, 0.18, 0.16}
	case "tan":
		return mslbColorRGB{0.60, 0.49, 0.34}, mslbColorRGB{0.76, 0.70, 0.58}, mslbColorRGB{0.44, 0.34, 0.22}
	case "plaid":
		return mslbColorRGB{0.22, 0.32, 0.24}, mslbColorRGB{0.74, 0.22, 0.18}, mslbColorRGB{0.16, 0.18, 0.20}
	default:
		return mslbColorRGB{0.84, 0.34, 0.10}, mslbColorRGB{0.20, 0.23, 0.28}, mslbColorRGB{0.92, 0.56, 0.16}
	}
}

func mslbResolvePalette(preset, colorName string) mslbPalette {
	shell, lining, accent := mslbShellColorsForName(colorName)
	pal := mslbPalette{
		shell:      shell,
		lining:     lining,
		accent:     accent,
		pad:        mslbColorRGB{0.24, 0.27, 0.31},
		straps:     mslbColorRGB{0.14, 0.15, 0.17},
		hardware:   mslbColorRGB{0.74, 0.62, 0.28}, // brass zipper/buckles
		pillow:     mslbColorRGB{0.82, 0.80, 0.74},
		glow:       mslbColorRGB{1.00, 0.76, 0.36},
		shellRough: 0.52,
		padRough:   0.86,
		hwMetal:    0.82,
		hwRough:    0.32,
	}

	switch preset {
	case "mummy":
		pal.shellRough = 0.46
		pal.pad = mslbColorRGB{0.26, 0.31, 0.36} // closed-cell blue-slate foam pad
	case "rectangular":
		pal.shellRough = 0.80
		pal.pad = mslbColorRGB{0.30, 0.34, 0.30}
		pal.pillow = mslbColorRGB{0.86, 0.82, 0.74}
	case "rolled":
		pal.shellRough = 0.54
		pal.pad = mslbColorRGB{0.25, 0.28, 0.32}
		pal.straps = mslbColorRGB{0.12, 0.13, 0.15}
	case "cot":
		pal.shellRough = 0.76
		pal.pad = mslbColorRGB{0.31, 0.35, 0.24}      // olive-drab cot canvas
		pal.hardware = mslbColorRGB{0.72, 0.75, 0.78} // brushed aluminum cot frame
		pal.accent = mslbColorRGB{0.42, 0.34, 0.26}   // folded wool blanket
		pal.hwMetal = 0.86
		pal.hwRough = 0.28
	case "frontier":
		pal.shellRough = 0.88
		pal.pad = mslbColorRGB{0.34, 0.21, 0.12}    // oiled leather backing
		pal.accent = mslbColorRGB{0.48, 0.38, 0.28} // fur pelt blanket
		pal.straps = mslbColorRGB{0.28, 0.16, 0.09} // leather tie straps
		pal.pillow = mslbColorRGB{0.42, 0.28, 0.16} // carved wood pillow log
		pal.padRough = 0.68
	case "shelter":
		pal.shellRough = 0.48
		pal.pad = mslbColorRGB{0.13, 0.36, 0.68} // survival blue poly tarp
		pal.padRough = 0.44
		pal.straps = mslbColorRGB{0.26, 0.29, 0.22}   // tactical backpack canvas
		pal.hardware = mslbColorRGB{0.62, 0.64, 0.66} // steel lantern & grommets
		pal.pillow = mslbColorRGB{0.78, 0.76, 0.70}
	}
	return pal
}

type mslbBuilder struct {
	shell    *mslbSubmesh
	lining   *mslbSubmesh
	accent   *mslbSubmesh
	pad      *mslbSubmesh
	straps   *mslbSubmesh
	hardware *mslbSubmesh
	pillow   *mslbSubmesh
	glow     *mslbSubmesh
}

func mslbNewBuilder() *mslbBuilder {
	return &mslbBuilder{
		shell:    &mslbSubmesh{},
		lining:   &mslbSubmesh{},
		accent:   &mslbSubmesh{},
		pad:      &mslbSubmesh{},
		straps:   &mslbSubmesh{},
		hardware: &mslbSubmesh{},
		pillow:   &mslbSubmesh{},
		glow:     &mslbSubmesh{},
	}
}

func (b *mslbBuilder) allSubmeshes() []*mslbSubmesh {
	return []*mslbSubmesh{
		b.shell, b.lining, b.accent, b.pad, b.straps, b.hardware, b.pillow, b.glow,
	}
}

// mslbAddFoamPad adds a corrugated closed-cell foam sleeping mat resting at baseY.
func (b *mslbBuilder) addFoamPad(baseY, width, length, thickness float64, rng *mslbRNG) {
	nZ := 26
	nX := 12
	topGrid := make([][]mslbVec3, nZ+1)
	botGrid := make([][]mslbVec3, nZ+1)
	for iz := 0; iz <= nZ; iz++ {
		tz := float64(iz) / float64(nZ)
		z := (tz - 0.5) * length
		// Accordion ridge undulation along length.
		ridge := 0.0045 * math.Sin(tz*12.0*math.Pi)
		topGrid[iz] = make([]mslbVec3, nX+1)
		botGrid[iz] = make([]mslbVec3, nX+1)
		for ix := 0; ix <= nX; ix++ {
			tx := float64(ix) / float64(nX)
			x := (tx - 0.5) * width
			edgeTaper := 1.0
			if ix == 0 || ix == nX || iz == 0 || iz == nZ {
				edgeTaper = 0.55
			}
			micro := rng.rangeFloat(-0.0012, 0.0012)
			topY := baseY + thickness*edgeTaper + ridge + micro
			botY := baseY
			topGrid[iz][ix] = mslbVec3{x, topY, z}
			botGrid[iz][ix] = mslbVec3{x, botY, z}
		}
	}
	for iz := 0; iz < nZ; iz++ {
		for ix := 0; ix < nX; ix++ {
			u0, u1 := float64(ix)/float64(nX), float64(ix+1)/float64(nX)
			v0, v1 := float64(iz)/float64(nZ), float64(iz+1)/float64(nZ)
			// Top face
			b.pad.addFlatQuad(topGrid[iz][ix+1], topGrid[iz][ix], topGrid[iz+1][ix], topGrid[iz+1][ix+1], u1, v0, u0, v1)
			// Bottom face
			b.pad.addFlatQuad(botGrid[iz][ix+1], botGrid[iz][ix], botGrid[iz+1][ix], botGrid[iz+1][ix+1], u0, v0, u1, v1)
		}
	}
	// Perimeter skirt
	for ix := 0; ix < nX; ix++ {
		b.pad.addFlatQuad(botGrid[0][ix+1], botGrid[0][ix], topGrid[0][ix], topGrid[0][ix+1], 1, 0, 0, 1)
		b.pad.addFlatQuad(botGrid[nZ][ix], botGrid[nZ][ix+1], topGrid[nZ][ix+1], topGrid[nZ][ix], 1, 0, 0, 1)
	}
	for iz := 0; iz < nZ; iz++ {
		b.pad.addFlatQuad(botGrid[iz][0], botGrid[iz+1][0], topGrid[iz+1][0], topGrid[iz][0], 1, 0, 0, 1)
		b.pad.addFlatQuad(botGrid[iz+1][nX], botGrid[iz][nX], topGrid[iz][nX], topGrid[iz+1][nX], 1, 0, 0, 1)
	}
}

// mslbAddBagBody builds a horizontally baffled sleeping bag along Z (foot at -length/2, head at +length/2).
func (b *mslbBuilder) addBagBody(baseY, length, shoulderW, footW, maxH float64, mummy, openFlap, addPlaidStripes bool, baffles int, rng *mslbRNG) {
	nLong := baffles*4 + 8
	nCirc := 24
	rings := make([][]mslbVec3, nLong+1)

	baffleJitter := make([]float64, baffles+2)
	for i := range baffleJitter {
		baffleJitter[i] = rng.rangeFloat(0.92, 1.08)
	}

	for i := 0; i <= nLong; i++ {
		t := float64(i) / float64(nLong) // 0 = foot, 1 = head
		z := (t - 0.5) * length

		// Width profile along length.
		var halfW float64
		if mummy {
			switch {
			case t < 0.12:
				// Rounded footbox
				k := math.Sin((t / 0.12) * math.Pi * 0.5)
				halfW = 0.5 * footW * (0.45 + 0.55*k)
			case t < 0.72:
				// Taper from footbox to widest shoulder region
				u := (t - 0.12) / 0.60
				smooth := u * u * (3 - 2*u)
				halfW = 0.5 * (footW + (shoulderW-footW)*smooth)
			default:
				// Contoured mummy hood taper
				u := (t - 0.72) / 0.28
				halfW = 0.5 * shoulderW * math.Cos(u*math.Pi*0.44)
			}
		} else {
			// Classic rectangular bag with gently rounded corners.
			halfW = 0.5 * shoulderW
			if t < 0.05 {
				k := t / 0.05
				halfW *= 0.82 + 0.18*math.Sin(k*math.Pi*0.5)
			} else if t > 0.95 {
				k := (1.0 - t) / 0.05
				halfW *= 0.82 + 0.18*math.Sin(k*math.Pi*0.5)
			}
		}

		// Baffle puffiness wave.
		bafflePos := t * float64(baffles)
		bIdx := int(bafflePos)
		if bIdx >= len(baffleJitter) {
			bIdx = len(baffleJitter) - 1
		}
		rib := math.Abs(math.Sin(bafflePos * math.Pi))
		puff := (0.78 + 0.22*math.Pow(rib, 0.55)) * baffleJitter[bIdx]

		// End height taper.
		endEnv := 1.0
		if t < 0.08 {
			endEnv = 0.45 + 0.55*math.Sin((t/0.08)*math.Pi*0.5)
		} else if t > 0.88 {
			u := (t - 0.88) / 0.12
			endEnv = 0.42 + 0.58*math.Cos(u*math.Pi*0.5)
		}
		// Flatten upper chest cavity when open flap is folded back.
		cavityScale := 1.0
		if openFlap && t > 0.66 && t < 0.86 {
			u := (t - 0.66) / 0.20
			cavityScale = 1.0 - 0.52*math.Sin(u*math.Pi)
		}

		localH := maxH * puff * endEnv * cavityScale
		if localH < 0.035 {
			localH = 0.035
		}

		ring := make([]mslbVec3, nCirc)
		for j := 0; j < nCirc; j++ {
			ang := float64(j) / float64(nCirc) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			x := ca * halfW
			var y float64
			if sa >= 0 {
				// Plump domed top
				y = baseY + 0.025 + math.Pow(sa, 0.78)*(localH-0.025)
			} else {
				// Flat-ish grounded underside
				y = baseY + 0.025*(1.0+sa)
			}
			ring[j] = mslbVec3{x, y, z}
		}
		rings[i] = ring
	}
	b.shell.addLoftedTube(rings, true, true)

	// Contoured drawstring hood rim for mummy bags.
	if mummy {
		hoodZ := 0.34 * length
		hoodW := shoulderW * 0.38
		hoodH := maxH * 0.68
		nHood := 16
		var prev mslbVec3
		for i := 0; i <= nHood; i++ {
			ang := float64(i) / float64(nHood) * math.Pi // arch around top of head
			px := math.Cos(ang) * hoodW
			pz := hoodZ + math.Sin(ang)*length*0.14
			py := baseY + 0.05 + math.Sin(ang)*hoodH*0.55
			cur := mslbVec3{px, py, pz}
			if i > 0 {
				b.shell.addCylinder(prev, cur, 0.032, 0.032, 8, false, false)
				// Drawstring cord tucked along hood rim.
				cordPrev := mslbAdd(prev, mslbVec3{0, 0.024, -0.012})
				cordCur := mslbAdd(cur, mslbVec3{0, 0.024, -0.012})
				b.straps.addCylinder(cordPrev, cordCur, 0.006, 0.006, 6, false, false)
			}
			prev = cur
		}
		// Drawstring cord lock toggle on the left side of the hood.
		b.hardware.addBox(-hoodW*0.92, baseY+0.08, hoodZ-0.02, 0.022, 0.022, 0.028)
	}

	// Open top collar / folded-back flap revealing contrasting inner lining.
	if openFlap {
		zInnerStart := length * 0.16
		zInnerEnd := length * 0.36
		innerW := shoulderW * 0.74
		innerY := baseY + maxH*0.44

		// Recessed inner lining bed visible inside the open collar.
		b.lining.addBox(0, innerY, (zInnerStart+zInnerEnd)*0.5, innerW, 0.032, zInnerEnd-zInnerStart)

		// Folded-back triangular/angled collar flap draped across the upper chest.
		flapY := baseY + maxH*0.92
		pFL := mslbVec3{-shoulderW * 0.44, flapY + 0.018, zInnerStart}
		pFR := mslbVec3{shoulderW * 0.44, flapY + 0.012, zInnerStart}
		pBL := mslbVec3{-shoulderW * 0.34, flapY + 0.024, zInnerStart - length*0.15}
		pBR := mslbVec3{shoulderW * 0.42, flapY + 0.016, zInnerStart - length*0.09}
		thick := mslbVec3{0, 0.022, 0}

		// Upper surface of folded-back flap shows inner lining.
		b.lining.addFlatQuad(mslbAdd(pBR, thick), mslbAdd(pBL, thick), mslbAdd(pFL, thick), mslbAdd(pFR, thick), 1, 0, 0, 1)
		// Underside and edge thickness.
		b.shell.addFlatQuad(pBL, pBR, pFR, pFL, 0, 0, 1, 1)
		b.lining.addFlatQuad(pFL, pFR, mslbAdd(pFR, thick), mslbAdd(pFL, thick), 0, 0, 1, 1)
		b.lining.addFlatQuad(pBR, pBL, mslbAdd(pBL, thick), mslbAdd(pBR, thick), 0, 0, 1, 1)
		b.lining.addFlatQuad(pBL, pFL, mslbAdd(pFL, thick), mslbAdd(pBL, thick), 0, 0, 1, 1)
		b.lining.addFlatQuad(pFR, pBR, mslbAdd(pBR, thick), mslbAdd(pFR, thick), 0, 0, 1, 1)

		// Rolled lip along the fold crease.
		b.lining.addCylinder(
			mslbAdd(pFL, mslbVec3{0, 0.012, 0}),
			mslbAdd(pFR, mslbVec3{0, 0.012, 0}),
			0.020, 0.020, 10, true, true,
		)
	}

	// Optional plaid accent bands on rectangular / plaid bags.
	if addPlaidStripes {
		stripeZ := []float64{-0.26, -0.06, 0.14}
		for _, frac := range stripeZ {
			z := frac * length
			b.accent.addBox(0, baseY+maxH*0.92, z, shoulderW*0.86, 0.014, 0.045)
		}
		// Longitudinal plaid stripe accent.
		b.accent.addBox(-shoulderW*0.22, baseY+maxH*0.925, -0.06*length, 0.038, 0.012, length*0.64)
		b.accent.addBox(shoulderW*0.22, baseY+maxH*0.925, -0.06*length, 0.038, 0.012, length*0.64)
	}

	// Side zipper track seam along +X edge + metallic zipper pull.
	zipZ0 := -length * 0.36
	zipZ1 := length * 0.24
	if !openFlap {
		zipZ1 = length * 0.34
	}
	zipX0 := footW*0.48 + 0.006
	zipX1 := shoulderW*0.49 + 0.006
	zipY := baseY + maxH*0.42
	b.straps.addOrientedBox(mslbVec3{zipX0, zipY, zipZ0}, mslbVec3{zipX1, zipY, zipZ1}, 0.018, 0.014)
	// Metallic zipper slider and pull tab.
	sliderPos := mslbVec3{zipX1 + 0.008, zipY + 0.006, zipZ1}
	b.hardware.addBox(sliderPos.x, sliderPos.y, sliderPos.z, 0.016, 0.012, 0.024)
	b.hardware.addOrientedBox(
		sliderPos,
		mslbAdd(sliderPos, mslbVec3{0.018, -0.022, -0.010}),
		0.010, 0.005,
	)
}

func (b *mslbBuilder) buildMummy(opts mslbOptions, rng *mslbRNG) {
	baseY := 0.0
	if opts.Pad {
		b.addFoamPad(0.0, 0.72, 1.98, 0.026, rng)
		baseY = 0.026
	}
	b.addBagBody(baseY, 2.08, 0.82, 0.50, 0.23, true, opts.Open, opts.Color == "plaid", 10, rng)
	if opts.Pillow {
		b.pillow.addRoundedPillow(0, baseY+0.09, 0.72, 0.40, 0.11, 0.27, 16, 10)
	}
}

func (b *mslbBuilder) buildRectangular(opts mslbOptions, rng *mslbRNG) {
	baseY := 0.0
	if opts.Pad {
		b.addFoamPad(0.0, 0.92, 2.04, 0.024, rng)
		baseY = 0.024
	}
	b.addBagBody(baseY, 1.98, 0.88, 0.86, 0.20, false, opts.Open, true, 8, rng)
	if opts.Pillow {
		b.pillow.addRoundedPillow(0, baseY+0.11, 0.76, 0.52, 0.13, 0.34, 18, 12)
	}
}

func (b *mslbBuilder) buildRolled(opts mslbOptions, rng *mslbRNG) {
	baseY := 0.0
	if opts.Pad {
		// Compact ground mat / folded pad beneath the rolled bedroll.
		b.addFoamPad(0.0, 0.78, 0.52, 0.020, rng)
		baseY = 0.020
	}

	rollLen := 0.56
	rollR := 0.155
	cy := baseY + rollR
	strapX := []float64{-0.17, 0.17}

	// Build cinched rolled sleeping bag cylinder along X.
	nX := 28
	nCirc := 28
	rings := make([][]mslbVec3, nX+1)
	for ix := 0; ix <= nX; ix++ {
		tx := float64(ix) / float64(nX)
		x := (tx - 0.5) * rollLen
		// Slight strap cinch grooves at strapX positions.
		cinch := 0.0
		for _, sx := range strapX {
			d := (x - sx) / 0.038
			cinch += 0.015 * math.Exp(-d*d)
		}
		// Slight end bevel.
		endPinch := 1.0
		if tx < 0.06 {
			endPinch = 0.90 + 0.10*(tx/0.06)
		} else if tx > 0.94 {
			endPinch = 0.90 + 0.10*((1.0-tx)/0.06)
		}
		rLocal := (rollR - cinch) * endPinch
		ring := make([]mslbVec3, nCirc)
		for j := 0; j < nCirc; j++ {
			ang := float64(j) / float64(nCirc) * 2 * math.Pi
			// Subtle organic fabric wave.
			wobble := 1.0 + 0.018*math.Sin(ang*5.0+tx*4.0) + rng.rangeFloat(-0.004, 0.004)
			y := cy + math.Sin(ang)*rLocal*wobble
			z := math.Cos(ang) * rLocal * wobble
			ring[j] = mslbVec3{x, y, z}
		}
		rings[ix] = ring
	}
	b.shell.addLoftedTube(rings, true, true)

	// Concentric rolled-fabric spiral end rings on both ends (-X and +X) so it reads as rolled layers.
	for _, sign := range []float64{-1.0, 1.0} {
		xOut := sign * (rollLen*0.5 + 0.002)
		xIn := sign * (rollLen*0.5 - 0.006)
		b.lining.addCylinder(mslbVec3{xIn, cy, 0}, mslbVec3{xOut, cy, 0}, rollR*0.76, rollR*0.76, 20, true, true)
		b.shell.addCylinder(mslbVec3{xIn, cy, 0}, mslbVec3{xOut + sign*0.003, cy, 0}, rollR*0.52, rollR*0.52, 18, true, true)
		b.lining.addCylinder(mslbVec3{xIn, cy, 0}, mslbVec3{xOut + sign*0.006, cy, 0}, rollR*0.28, rollR*0.28, 14, true, true)
	}

	// Twin nylon compression straps with buckles.
	for _, sx := range strapX {
		b.straps.addTorusRing(mslbVec3{sx, cy, 0}, mslbVec3{1, 0, 0}, rollR-0.006, 0.014, 24, 8)
		// Side-release buckle mounted on the upper front quadrant.
		buckY := cy + (rollR+0.008)*0.82
		buckZ := (rollR + 0.008) * 0.57
		b.hardware.addBox(sx, buckY, buckZ, 0.036, 0.018, 0.048)
		// Loose strap tail hanging slightly below buckle.
		b.straps.addOrientedBox(
			mslbVec3{sx, buckY - 0.01, buckZ + 0.02},
			mslbVec3{sx, buckY - 0.055, buckZ + 0.055},
			0.024, 0.006,
		)
	}

	// Webbing carry handle bridging between the two straps on top.
	handleY := cy + rollR + 0.024
	b.straps.addOrientedBox(mslbVec3{strapX[0], cy + rollR, 0}, mslbVec3{strapX[0] + 0.03, handleY, 0}, 0.026, 0.009)
	b.straps.addOrientedBox(mslbVec3{strapX[0] + 0.03, handleY, 0}, mslbVec3{strapX[1] - 0.03, handleY, 0}, 0.028, 0.012)
	b.straps.addOrientedBox(mslbVec3{strapX[1] - 0.03, handleY, 0}, mslbVec3{strapX[1], cy + rollR, 0}, 0.026, 0.009)

	// Optional tucked camp pillow strapped behind the bedroll.
	if opts.Pillow {
		b.pillow.addRoundedPillow(0, baseY+0.075, -rollR-0.11, 0.34, 0.11, 0.22, 14, 10)
	}
}

func (b *mslbBuilder) buildCot(opts mslbOptions, rng *mslbRNG) {
	cotLen := 2.02
	cotW := 0.78
	cotH := 0.42
	railR := 0.017

	// Longitudinal aluminum side rails.
	for _, signX := range []float64{-1.0, 1.0} {
		x := signX * (cotW * 0.5)
		b.hardware.addCylinder(mslbVec3{x, cotH, -cotLen * 0.5}, mslbVec3{x, cotH, cotLen * 0.5}, railR, railR, 10, true, true)
	}
	// End spreader bars.
	for _, signZ := range []float64{-1.0, 1.0} {
		z := signZ * (cotLen * 0.5)
		b.hardware.addCylinder(mslbVec3{-cotW * 0.5, cotH, z}, mslbVec3{cotW * 0.5, cotH, z}, railR*0.95, railR*0.95, 10, true, true)
	}

	// 3 pairs of folding X-legs along Z with foot caps.
	legZs := []float64{-0.76, 0.0, 0.76}
	for _, lz := range legZs {
		xHalf := cotW*0.5 - 0.02
		// Diagonal 1: left-top to right-bottom
		b.hardware.addOrientedBox(mslbVec3{-xHalf, cotH - 0.01, lz}, mslbVec3{xHalf, 0.015, lz}, 0.024, 0.022)
		// Diagonal 2: right-top to left-bottom
		b.hardware.addOrientedBox(mslbVec3{xHalf, cotH - 0.01, lz}, mslbVec3{-xHalf, 0.015, lz}, 0.024, 0.022)
		// Center pivot bolt
		b.hardware.addCylinder(mslbVec3{0, cotH * 0.5, lz - 0.022}, mslbVec3{0, cotH * 0.5, lz + 0.022}, 0.012, 0.012, 8, true, true)
		// Rubber foot pads
		b.straps.addBox(-xHalf, 0.012, lz, 0.044, 0.024, 0.044)
		b.straps.addBox(xHalf, 0.012, lz, 0.044, 0.024, 0.044)
	}

	// Tensioned olive-drab canvas sleeping deck with slight sag.
	nX, nZ := 12, 20
	deckTop := make([][]mslbVec3, nZ+1)
	deckBot := make([][]mslbVec3, nZ+1)
	for iz := 0; iz <= nZ; iz++ {
		tz := float64(iz) / float64(nZ)
		z := (tz - 0.5) * (cotLen - 0.04)
		deckTop[iz] = make([]mslbVec3, nX+1)
		deckBot[iz] = make([]mslbVec3, nX+1)
		for ix := 0; ix <= nX; ix++ {
			tx := float64(ix) / float64(nX)
			x := (tx - 0.5) * cotW
			// Subtle center sag across width.
			sag := 0.018 * math.Sin(tx*math.Pi)
			y := cotH + 0.012 - sag
			deckTop[iz][ix] = mslbVec3{x, y, z}
			deckBot[iz][ix] = mslbVec3{x, y - 0.010, z}
		}
	}
	for iz := 0; iz < nZ; iz++ {
		for ix := 0; ix < nX; ix++ {
			u0, u1 := float64(ix)/float64(nX), float64(ix+1)/float64(nX)
			v0, v1 := float64(iz)/float64(nZ), float64(iz+1)/float64(nZ)
			b.pad.addFlatQuad(deckTop[iz][ix+1], deckTop[iz][ix], deckTop[iz+1][ix], deckTop[iz+1][ix+1], u1, v0, u0, v1)
			b.pad.addFlatQuad(deckBot[iz][ix+1], deckBot[iz][ix], deckBot[iz+1][ix], deckBot[iz+1][ix+1], u0, v0, u1, v1)
		}
	}

	// Sleeping bag resting on top of the cot deck.
	bagBaseY := cotH + 0.008
	b.addBagBody(bagBaseY, 1.88, 0.72, 0.64, 0.19, false, opts.Open, opts.Color == "plaid", 8, rng)

	// Folded wool blanket stacked neatly across the foot end of the cot.
	b.accent.addBox(0, bagBaseY+0.205, -0.64, 0.70, 0.065, 0.42)
	b.accent.addCylinder(mslbVec3{-0.35, bagBaseY + 0.205, -0.43}, mslbVec3{0.35, bagBaseY + 0.205, -0.43}, 0.032, 0.032, 10, true, true)
	b.accent.addCylinder(mslbVec3{-0.35, bagBaseY + 0.205, -0.85}, mslbVec3{0.35, bagBaseY + 0.205, -0.85}, 0.032, 0.032, 10, true, true)

	if opts.Pillow {
		b.pillow.addRoundedPillow(0, bagBaseY+0.10, 0.74, 0.44, 0.11, 0.28, 16, 10)
	}
}

func (b *mslbBuilder) buildFrontier(opts mslbOptions, rng *mslbRNG) {
	baseY := 0.0
	if opts.Pad {
		// Oiled leather backing mat with slightly curled corners.
		b.addFoamPad(0.0, 0.96, 2.10, 0.018, rng)
		baseY = 0.018
	}

	// Thick quilted wool bedroll body.
	b.addBagBody(baseY, 1.94, 0.84, 0.78, 0.18, false, opts.Open, false, 7, rng)

	// Layered fur pelt blanket draped across the lower and mid body.
	peltBaseY := baseY + 0.17
	nPeltZ := 12
	nPeltX := 10
	peltTop := make([][]mslbVec3, nPeltZ+1)
	peltBot := make([][]mslbVec3, nPeltZ+1)
	for iz := 0; iz <= nPeltZ; iz++ {
		tz := float64(iz) / float64(nPeltZ)
		z := -0.78 + tz*1.08
		// Organic irregular pelt silhouette width.
		wScale := 0.88 + 0.16*math.Sin(tz*math.Pi*2.3) + 0.08*math.Cos(tz*math.Pi*5.0)
		peltTop[iz] = make([]mslbVec3, nPeltX+1)
		peltBot[iz] = make([]mslbVec3, nPeltX+1)
		for ix := 0; ix <= nPeltX; ix++ {
			tx := float64(ix) / float64(nPeltX)
			u := tx*2.0 - 1.0 // -1..1
			x := u * 0.44 * wScale
			// Drape over curved bedroll cross-section.
			arch := math.Cos(u * math.Pi * 0.48)
			tuft := 0.012 * math.Abs(math.Sin(tx*9.0*math.Pi+tz*6.0*math.Pi))
			y := peltBaseY*arch + baseY*(1.0-arch) + 0.025 + tuft + rng.rangeFloat(-0.004, 0.004)
			peltTop[iz][ix] = mslbVec3{x, y + 0.022, z}
			peltBot[iz][ix] = mslbVec3{x, y, z}
		}
	}
	for iz := 0; iz < nPeltZ; iz++ {
		for ix := 0; ix < nPeltX; ix++ {
			u0, u1 := float64(ix)/float64(nPeltX), float64(ix+1)/float64(nPeltX)
			v0, v1 := float64(iz)/float64(nPeltZ), float64(iz+1)/float64(nPeltZ)
			b.accent.addFlatQuad(peltTop[iz][ix+1], peltTop[iz][ix], peltTop[iz+1][ix], peltTop[iz+1][ix+1], u1, v0, u0, v1)
			b.accent.addFlatQuad(peltBot[iz][ix+1], peltBot[iz][ix], peltBot[iz+1][ix], peltBot[iz+1][ix+1], u0, v0, u1, v1)
		}
	}

	// Leather tie straps with brass buckles resting near the foot end.
	for _, zPos := range []float64{-0.88, -0.58} {
		b.straps.addBox(0, baseY+0.010, zPos, 0.94, 0.012, 0.036)
		b.hardware.addBox(0.45, baseY+0.016, zPos, 0.036, 0.018, 0.044)
	}

	// Carved wooden pillow log at the head end.
	if opts.Pillow {
		logY := baseY + 0.075
		b.pillow.addCylinder(mslbVec3{-0.28, logY, 0.84}, mslbVec3{0.28, logY, 0.84}, 0.074, 0.072, 14, true, true)
	}
}

func (b *mslbBuilder) buildShelter(opts mslbOptions, rng *mslbRNG) {
	baseY := 0.0
	if opts.Pad {
		// Blue polyethylene survival tarp with wrinkled ground undulations and corner grommets.
		tarpW, tarpL := 1.72, 2.38
		nX, nZ := 18, 22
		topG := make([][]mslbVec3, nZ+1)
		botG := make([][]mslbVec3, nZ+1)
		for iz := 0; iz <= nZ; iz++ {
			tz := float64(iz) / float64(nZ)
			z := (tz - 0.5) * tarpL
			topG[iz] = make([]mslbVec3, nX+1)
			botG[iz] = make([]mslbVec3, nX+1)
			for ix := 0; ix <= nX; ix++ {
				tx := float64(ix) / float64(nX)
				x := (tx - 0.5) * tarpW
				wrinkle := 0.009*math.Sin(tx*7.0*math.Pi+tz*4.0*math.Pi) + 0.005*math.Cos(tz*9.0*math.Pi)
				if wrinkle < 0 {
					wrinkle = 0
				}
				topG[iz][ix] = mslbVec3{x, 0.012 + wrinkle, z}
				botG[iz][ix] = mslbVec3{x, 0.0, z}
			}
		}
		for iz := 0; iz < nZ; iz++ {
			for ix := 0; ix < nX; ix++ {
				u0, u1 := float64(ix)/float64(nX), float64(ix+1)/float64(nX)
				v0, v1 := float64(iz)/float64(nZ), float64(iz+1)/float64(nZ)
				b.pad.addFlatQuad(topG[iz][ix+1], topG[iz][ix], topG[iz+1][ix], topG[iz+1][ix+1], u1, v0, u0, v1)
				b.pad.addFlatQuad(botG[iz][ix+1], botG[iz][ix], botG[iz+1][ix], botG[iz+1][ix+1], u0, v0, u1, v1)
			}
		}
		// Four metallic corner grommets.
		for _, sx := range []float64{-1.0, 1.0} {
			for _, sz := range []float64{-1.0, 1.0} {
				gx := sx * (tarpW*0.5 - 0.06)
				gz := sz * (tarpL*0.5 - 0.06)
				b.hardware.addTorusRing(mslbVec3{gx, 0.015, gz}, mslbVec3{0, 1, 0}, 0.018, 0.005, 12, 6)
			}
		}
		baseY = 0.014
	}

	// Sleeping bag laid slightly left of center on the tarp.
	bagBuilder := mslbNewBuilder()
	bagBuilder.addBagBody(baseY, 2.02, 0.80, 0.50, 0.22, true, opts.Open, opts.Color == "plaid", 10, rng)
	if opts.Pillow {
		bagBuilder.pillow.addRoundedPillow(0, baseY+0.09, 0.70, 0.38, 0.11, 0.26, 16, 10)
	}
	bagAngle := rng.rangeFloat(-0.07, 0.07)
	for _, sm := range bagBuilder.allSubmeshes() {
		sm.rotateY(bagAngle)
		sm.transform(func(v mslbVec3) mslbVec3 {
			return mslbVec3{v.x - 0.24, v.y, v.z}
		})
	}
	mslbMergeSubmesh(b.shell, bagBuilder.shell)
	mslbMergeSubmesh(b.lining, bagBuilder.lining)
	mslbMergeSubmesh(b.accent, bagBuilder.accent)
	mslbMergeSubmesh(b.straps, bagBuilder.straps)
	mslbMergeSubmesh(b.hardware, bagBuilder.hardware)
	mslbMergeSubmesh(b.pillow, bagBuilder.pillow)

	// Camp lantern beside the head of the bag (+X, +Z).
	lx, lz := 0.54, 0.68
	// Fuel reservoir base
	b.hardware.addCylinder(mslbVec3{lx, baseY, lz}, mslbVec3{lx, baseY + 0.075, lz}, 0.088, 0.074, 16, true, true)
	// Emissive glass globe
	b.glow.addCylinder(mslbVec3{lx, baseY + 0.075, lz}, mslbVec3{lx, baseY + 0.215, lz}, 0.062, 0.062, 16, true, true)
	// Top ventilator cap
	b.hardware.addCylinder(mslbVec3{lx, baseY + 0.215, lz}, mslbVec3{lx, baseY + 0.265, lz}, 0.082, 0.032, 16, true, true)
	b.hardware.addCylinder(mslbVec3{lx, baseY + 0.265, lz}, mslbVec3{lx, baseY + 0.285, lz}, 0.018, 0.018, 10, true, true)
	// 4 vertical protective cage struts
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		dx, dz := math.Cos(ang)*0.072, math.Sin(ang)*0.072
		b.hardware.addCylinder(mslbVec3{lx + dx, baseY + 0.072, lz + dz}, mslbVec3{lx + dx, baseY + 0.220, lz + dz}, 0.005, 0.005, 6, false, false)
	}
	// Arched wire carry handle
	b.hardware.addTorusRing(mslbVec3{lx, baseY + 0.285, lz}, mslbVec3{0, 0, 1}, 0.055, 0.005, 16, 6)

	// Hiking / survival backpack propped beside the middle of the bag (+X, -Z).
	px, pz := 0.52, -0.18
	// Main pack body
	b.straps.addBox(px, baseY+0.19, pz, 0.32, 0.38, 0.44)
	// Top storm lid flap
	b.accent.addBox(px, baseY+0.39, pz+0.02, 0.34, 0.07, 0.40)
	// Front utility pocket
	b.straps.addBox(px-0.01, baseY+0.16, pz+0.24, 0.24, 0.20, 0.08)
	// Side canteen pouch
	b.straps.addCylinder(mslbVec3{px + 0.18, baseY + 0.06, pz}, mslbVec3{px + 0.18, baseY + 0.24, pz}, 0.055, 0.055, 12, true, true)
	// Twin lid lash buckles
	b.hardware.addBox(px-0.09, baseY+0.31, pz+0.23, 0.028, 0.036, 0.020)
	b.hardware.addBox(px+0.09, baseY+0.31, pz+0.23, 0.028, 0.036, 0.020)
	// Shoulder straps resting on the back side
	b.accent.addOrientedBox(mslbVec3{px - 0.08, baseY + 0.36, pz - 0.23}, mslbVec3{px - 0.10, baseY + 0.06, pz - 0.25}, 0.055, 0.016)
	b.accent.addOrientedBox(mslbVec3{px + 0.08, baseY + 0.36, pz - 0.23}, mslbVec3{px + 0.10, baseY + 0.06, pz - 0.25}, 0.055, 0.016)
}

func mslbMergeSubmesh(dst, src *mslbSubmesh) {
	if len(src.positions) == 0 {
		return
	}
	base := uint32(len(dst.positions))
	dst.positions = append(dst.positions, src.positions...)
	dst.normals = append(dst.normals, src.normals...)
	dst.uvs = append(dst.uvs, src.uvs...)
	for _, idx := range src.indices {
		dst.indices = append(dst.indices, base+idx)
	}
}

func mslbBuild(opts mslbOptions) (*scenemodel.Built, mslbReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mslbDefaultPreset
	}
	colorName := strings.ToLower(strings.TrimSpace(opts.Color))
	if colorName == "" {
		colorName = mslbDefaultColorForPreset(preset)
	}
	scale := opts.Scale
	if scale == 0 {
		scale = mslbDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return nil, mslbReport{}, fmt.Errorf("gen mesh sleepingbag: scale must be finite and > 0, got %v", scale)
	}

	opts.Preset = preset
	opts.Color = colorName
	opts.Scale = scale

	rng := mslbNewRNG(opts.Seed)
	b := mslbNewBuilder()

	switch preset {
	case "mummy":
		b.buildMummy(opts, rng)
	case "rectangular":
		b.buildRectangular(opts, rng)
	case "rolled":
		b.buildRolled(opts, rng)
	case "cot":
		b.buildCot(opts, rng)
	case "frontier":
		b.buildFrontier(opts, rng)
	case "shelter":
		b.buildShelter(opts, rng)
	default:
		return nil, mslbReport{}, fmt.Errorf("gen mesh sleepingbag: unknown style %q", preset)
	}

	// Apply uniform scale and ground cleanly onto Y = 0.
	minY := math.Inf(1)
	for _, sm := range b.allSubmeshes() {
		for i := range sm.positions {
			p := sm.positions[i]
			sx, sy, sz := float64(p.X)*scale, float64(p.Y)*scale, float64(p.Z)*scale
			sm.positions[i] = math3d.Vec3{X: float32(sx), Y: float32(sy), Z: float32(sz)}
			if sy < minY {
				minY = sy
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 0 {
		shift := float32(-minY)
		for _, sm := range b.allSubmeshes() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	pal := mslbResolvePalette(preset, colorName)
	type mslbMatSpec struct {
		name      string
		sub       *mslbSubmesh
		color     mslbColorRGB
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	specs := []mslbMatSpec{
		{
			name:      "sleepingbag_shell",
			sub:       b.shell,
			color:     pal.shell,
			roughness: pal.shellRough,
			metallic:  0.02,
		},
		{
			name:      "sleepingbag_lining",
			sub:       b.lining,
			color:     pal.lining,
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			name:      "sleepingbag_accent",
			sub:       b.accent,
			color:     pal.accent,
			roughness: 0.84,
			metallic:  0.0,
		},
		{
			name:      "sleepingbag_pad",
			sub:       b.pad,
			color:     pal.pad,
			roughness: pal.padRough,
			metallic:  0.02,
		},
		{
			name:      "sleepingbag_straps",
			sub:       b.straps,
			color:     pal.straps,
			roughness: 0.72,
			metallic:  0.04,
		},
		{
			name:      "sleepingbag_hardware",
			sub:       b.hardware,
			color:     pal.hardware,
			roughness: pal.hwRough,
			metallic:  pal.hwMetal,
		},
		{
			name:      "sleepingbag_pillow",
			sub:       b.pillow,
			color:     pal.pillow,
			roughness: 0.85,
			metallic:  0.0,
		},
		{
			name:      "sleepingbag_lantern_glow",
			sub:       b.glow,
			color:     pal.glow,
			roughness: 0.18,
			metallic:  0.0,
			emissive: math3d.Vec3{
				X: float32(pal.glow[0] * 1.6),
				Y: float32(pal.glow[1] * 1.4),
				Z: float32(pal.glow[2] * 1.1),
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 || len(sp.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sp.name,
			BaseColor: math3d.Vec4{
				X: float32(sp.color[0]),
				Y: float32(sp.color[1]),
				Z: float32(sp.color[2]),
				W: 1.0,
			},
			Roughness: sp.roughness,
			Metallic:  sp.metallic,
			Emissive:  sp.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sp.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sleepingbag")
	if err := root.AddChild(node); err != nil {
		return nil, mslbReport{}, fmt.Errorf("gen mesh sleepingbag: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sleepingbag": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sleepingbag",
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

	rep := mslbReport{
		Preset:    preset,
		Color:     colorName,
		Scale:     scale,
		Pad:       opts.Pad,
		Pillow:    opts.Pillow,
		Open:      opts.Open,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mslbCleanVec3(bMin),
		BoundsMax: mslbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mslbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func mslbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsleepingbag-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}

func mslbWriteGLB(outPath string, opts mslbOptions) (mslbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mslbReport{}, errors.New("gen mesh sleepingbag: output path is required")
	}
	built, rep, err := mslbBuild(opts)
	if err != nil {
		return mslbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mslbReport{}, fmt.Errorf("gen mesh sleepingbag: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mslbReport{}, fmt.Errorf("gen mesh sleepingbag: mkdir: %w", err)
	}
	if err := mslbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mslbReport{}, fmt.Errorf("gen mesh sleepingbag: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
