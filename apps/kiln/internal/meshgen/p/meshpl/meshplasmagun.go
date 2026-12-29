package meshpl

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

const (
	mplgDefaultStyle = "rifle"
	mplgDefaultScale = 1.0
	mplgDefaultSeed  = int64(1)
)

var MeshplasmagunCommand = &clikit.Command{
	Name:    "meshplasmagun",
	Summary: "Generate procedural sci-fi infantry plasma rifle, alien plasma pistol, and heavy squad plasma cannon GLBs",
	Define:  mplgDefine,
}

type mplgOptions struct {
	Style    string
	Scale    float64
	Energy   string
	Finish   string
	Optic    bool
	OpticSet bool
	Seed     int64
}

type mplgReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Finish    string     `json:"finish"`
	Energy    string     `json:"energy"`
	Scale     float64    `json:"scale"`
	Optic     bool       `json:"optic"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mplgResult struct {
	clikit.Result
	mplgReport
}

func mplgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		scale   float64
		energy  string
		finish  string
		optic   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mplgDefaultStyle, "weapon `style`: rifle, pistol, or cannon")
	fs.Float64Var(&scale, "scale", mplgDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.StringVar(&energy, "energy", "", "plasma energy `color`: cyan, green, or magenta (empty uses style default)")
	fs.StringVar(&finish, "finish", "", "hull surface `finish`: slate, white, stealth, or alien (empty uses style default)")
	fs.BoolVar(&optic, "optic", false, "include top reflex optic or targeting pod (default true for rifle, false otherwise)")
	fs.Int64Var(&seed, "seed", mplgDefaultSeed, "deterministic PRNG `seed` for variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh plasmagun takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh plasmagun needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "rifle", "pistol", "cannon":
		default:
			return clikit.Usagef("-style must be rifle, pistol, or cannon, got %q", style)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		energy = strings.ToLower(strings.TrimSpace(energy))
		if energy != "" {
			switch energy {
			case "cyan", "green", "magenta":
			default:
				return clikit.Usagef("-energy must be cyan, green, or magenta, got %q", energy)
			}
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "slate", "white", "stealth", "alien":
			default:
				return clikit.Usagef("-finish must be slate, white, stealth, or alien, got %q", finish)
			}
		}

		opticSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "optic" {
				opticSet = true
			}
		})

		opts := mplgOptions{
			Style:    style,
			Scale:    scale,
			Energy:   energy,
			Finish:   finish,
			Optic:    optic,
			OpticSet: opticSet,
			Seed:     seed,
		}

		rep, err := mplgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mplgResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshplasmagun"},
			mplgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, finish=%s, energy=%s, optic=%v, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Finish, rep.Energy, rep.Optic,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mplgRNG is a deterministic splitmix64-backed PRNG.
type mplgRNG struct {
	state uint64
}

func mplgNewRNG(seed int64) *mplgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mplgRNG{state: s}
}

func (r *mplgRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mplgRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mplgRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mplgRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// mplgVec3 is a double-precision 3D vector used during procedural construction.
type mplgVec3 struct {
	x, y, z float64
}

// mplgVec2 is a double-precision 2D point used for extruded side profiles.
type mplgVec2 struct {
	x, y float64
}

func mplgAdd3(a, b mplgVec3) mplgVec3 {
	return mplgVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mplgSub3(a, b mplgVec3) mplgVec3 {
	return mplgVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mplgScale3(a mplgVec3, s float64) mplgVec3 {
	return mplgVec3{a.x * s, a.y * s, a.z * s}
}

func mplgDot3(a, b mplgVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mplgCross3(a, b mplgVec3) mplgVec3 {
	return mplgVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mplgLen3(v mplgVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mplgNorm3(v mplgVec3) mplgVec3 {
	l := mplgLen3(v)
	if l < 1e-12 {
		return mplgVec3{0, 1, 0}
	}
	inv := 1.0 / l
	return mplgVec3{v.x * inv, v.y * inv, v.z * inv}
}

func mplgBasis(dir mplgVec3, upHint mplgVec3) (mplgVec3, mplgVec3, mplgVec3) {
	fwd := mplgNorm3(dir)
	side := mplgCross3(fwd, upHint)
	if mplgLen3(side) < 1e-6 {
		alt := mplgVec3{0, 0, 1}
		if math.Abs(fwd.z) > 0.9 {
			alt = mplgVec3{1, 0, 0}
		}
		side = mplgCross3(fwd, alt)
	}
	side = mplgNorm3(side)
	up := mplgNorm3(mplgCross3(side, fwd))
	return fwd, side, up
}

// mplgSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mplgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mplgSubmesh) addVertex(p, n mplgVec3, u, v float64) uint32 {
	n = mplgNorm3(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mplgSubmesh) addTri(a, b, c uint32) {
	if a == b || b == c || a == c {
		return
	}
	m.indices = append(m.indices, a, b, c)
}

func (m *mplgSubmesh) addFlatQuad(p0, p1, p2, p3 mplgVec3) {
	e1 := mplgSub3(p1, p0)
	e2 := mplgSub3(p2, p0)
	n := mplgCross3(e1, e2)
	if mplgLen3(n) < 1e-10 {
		n = mplgCross3(mplgSub3(p2, p0), mplgSub3(p3, p0))
		if mplgLen3(n) < 1e-10 {
			return
		}
	}
	n = mplgNorm3(n)
	uLen := mplgLen3(e1)
	vLen := mplgLen3(mplgSub3(p3, p0))
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, uLen, 0)
	i2 := m.addVertex(p2, n, uLen, vLen)
	i3 := m.addVertex(p3, n, 0, vLen)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mplgSubmesh) addBox(center, size mplgVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	cx, cy, cz := center.x, center.y, center.z
	v000 := mplgVec3{cx - hx, cy - hy, cz - hz}
	v100 := mplgVec3{cx + hx, cy - hy, cz - hz}
	v110 := mplgVec3{cx + hx, cy + hy, cz - hz}
	v010 := mplgVec3{cx - hx, cy + hy, cz - hz}
	v001 := mplgVec3{cx - hx, cy - hy, cz + hz}
	v101 := mplgVec3{cx + hx, cy - hy, cz + hz}
	v111 := mplgVec3{cx + hx, cy + hy, cz + hz}
	v011 := mplgVec3{cx - hx, cy + hy, cz + hz}

	// +X, -X, +Y, -Y, +Z, -Z with CCW outward winding.
	m.addFlatQuad(v101, v100, v110, v111)
	m.addFlatQuad(v000, v001, v011, v010)
	m.addFlatQuad(v011, v111, v110, v010)
	m.addFlatQuad(v000, v100, v101, v001)
	m.addFlatQuad(v001, v101, v111, v011)
	m.addFlatQuad(v100, v000, v010, v110)
}

// addChamferedPrismX builds an octagonal-cross-section prism along the X axis
// with chamfered YZ corners for chunky sci-fi armor shrouds and receivers.
func (m *mplgSubmesh) addChamferedPrismX(x0, x1, cy, cz, hy, hz, bev float64) {
	if x1 <= x0+1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	b := math.Min(bev, math.Min(hy, hz)*0.45)
	if b <= 1e-6 {
		m.addBox(mplgVec3{(x0 + x1) * 0.5, cy, cz}, mplgVec3{x1 - x0, hy * 2, hz * 2})
		return
	}
	// 8 points in YZ plane ordered CCW when looking from +X toward -X.
	ring := [8][2]float64{
		{cy + hy, cz - hz + b},
		{cy + hy, cz + hz - b},
		{cy + hy - b, cz + hz},
		{cy - hy + b, cz + hz},
		{cy - hy, cz + hz - b},
		{cy - hy, cz - hz + b},
		{cy - hy + b, cz - hz},
		{cy + hy - b, cz - hz},
	}
	n := len(ring)
	// Side quads.
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0 := mplgVec3{x0, ring[i][0], ring[i][1]}
		p1 := mplgVec3{x1, ring[i][0], ring[i][1]}
		p2 := mplgVec3{x1, ring[j][0], ring[j][1]}
		p3 := mplgVec3{x0, ring[j][0], ring[j][1]}
		m.addFlatQuad(p0, p3, p2, p1)
	}
	// +X cap.
	cPos := m.addVertex(mplgVec3{x1, cy, cz}, mplgVec3{1, 0, 0}, 0.5, 0.5)
	capPos := make([]uint32, n)
	for i := 0; i < n; i++ {
		u := 0.5 + (ring[i][1]-cz)/(2*hz)
		v := 0.5 + (ring[i][0]-cy)/(2*hy)
		capPos[i] = m.addVertex(mplgVec3{x1, ring[i][0], ring[i][1]}, mplgVec3{1, 0, 0}, u, v)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.addTri(cPos, capPos[i], capPos[j])
	}
	// -X cap.
	cNeg := m.addVertex(mplgVec3{x0, cy, cz}, mplgVec3{-1, 0, 0}, 0.5, 0.5)
	capNeg := make([]uint32, n)
	for i := 0; i < n; i++ {
		u := 0.5 + (ring[i][1]-cz)/(2*hz)
		v := 0.5 + (ring[i][0]-cy)/(2*hy)
		capNeg[i] = m.addVertex(mplgVec3{x0, ring[i][0], ring[i][1]}, mplgVec3{-1, 0, 0}, u, v)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.addTri(cNeg, capNeg[j], capNeg[i])
	}
}

// addOrientedBox sweeps a rectangular box from p0 to p1 with half-width (side) and half-height (up).
func (m *mplgSubmesh) addOrientedBox(p0, p1 mplgVec3, halfW, halfH float64, upHint mplgVec3) {
	dir := mplgSub3(p1, p0)
	if mplgLen3(dir) < 1e-6 || halfW <= 1e-6 || halfH <= 1e-6 {
		return
	}
	_, side, up := mplgBasis(dir, upHint)
	sw := mplgScale3(side, halfW)
	uh := mplgScale3(up, halfH)

	a0 := mplgAdd3(mplgSub3(p0, sw), mplgScale3(uh, -1))
	a1 := mplgAdd3(mplgAdd3(p0, sw), mplgScale3(uh, -1))
	a2 := mplgAdd3(mplgAdd3(p0, sw), uh)
	a3 := mplgAdd3(mplgSub3(p0, sw), uh)

	b0 := mplgAdd3(mplgSub3(p1, sw), mplgScale3(uh, -1))
	b1 := mplgAdd3(mplgAdd3(p1, sw), mplgScale3(uh, -1))
	b2 := mplgAdd3(mplgAdd3(p1, sw), uh)
	b3 := mplgAdd3(mplgSub3(p1, sw), uh)

	// End caps.
	m.addFlatQuad(a0, a3, a2, a1)
	m.addFlatQuad(b0, b1, b2, b3)
	// Four sides.
	m.addFlatQuad(a0, a1, b1, b0)
	m.addFlatQuad(a1, a2, b2, b1)
	m.addFlatQuad(a2, a3, b3, b2)
	m.addFlatQuad(a3, a0, b0, b3)
}

// addCylinder creates a tapered cylinder or frustum between p0 and p1.
func (m *mplgSubmesh) addCylinder(p0, p1 mplgVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := mplgSub3(p1, p0)
	length := mplgLen3(dir)
	if length < 1e-6 || segs < 3 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	fwd, side, up := mplgBasis(dir, mplgVec3{0, 1, 0})
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mplgAdd3(mplgScale3(side, ca), mplgScale3(up, sa))
		n := mplgNorm3(mplgAdd3(rad, mplgScale3(fwd, slope)))
		q0 := mplgAdd3(p0, mplgScale3(rad, r0))
		q1 := mplgAdd3(p1, mplgScale3(rad, r1))
		ring0[i] = m.addVertex(q0, n, t, 0)
		ring1[i] = m.addVertex(q1, n, t, length)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mplgScale3(fwd, -1)
		c0 := m.addVertex(p0, n0, 0.5, 0.5)
		pts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mplgAdd3(mplgScale3(side, ca), mplgScale3(up, sa))
			q := mplgAdd3(p0, mplgScale3(rad, r0))
			pts[i] = m.addVertex(q, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(c0, pts[j], pts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := fwd
		c1 := m.addVertex(p1, n1, 0.5, 0.5)
		pts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mplgAdd3(mplgScale3(side, ca), mplgScale3(up, sa))
			q := mplgAdd3(p1, mplgScale3(rad, r1))
			pts[i] = m.addVertex(q, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(c1, pts[i], pts[j])
		}
	}
}

// addTorusRing builds a circular torus centered at center around axis.
func (m *mplgSubmesh) addTorusRing(center, axis mplgVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majSegs < 6 || minSegs < 4 {
		return
	}
	ax, side, up := mplgBasis(axis, mplgVec3{0, 1, 0})
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mplgAdd3(mplgScale3(side, ct), mplgScale3(up, st))
		ringCenter := mplgAdd3(center, mplgScale3(radDir, majorR))
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mplgNorm3(mplgAdd3(mplgScale3(radDir, cp), mplgScale3(ax, sp)))
			p := mplgAdd3(ringCenter, mplgScale3(n, minorR))
			grid[i][j] = m.addVertex(p, n, u, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

// addEllipsoid builds a UV ellipsoid centered at center with semi-axes rx, ry, rz.
func (m *mplgSubmesh) addEllipsoid(center mplgVec3, rx, ry, rz float64, latSegs, lonSegs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || latSegs < 4 || lonSegs < 6 {
		return
	}
	grid := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[i] = make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dx, dy, dz := cp*ct, sp, cp*st
			p := mplgVec3{
				center.x + rx*dx,
				center.y + ry*dy,
				center.z + rz*dz,
			}
			n := mplgNorm3(mplgVec3{dx / rx, dy / ry, dz / rz})
			grid[i][j] = m.addVertex(p, n, u, v)
		}
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			a := grid[i][j]
			b := grid[i][j+1]
			c := grid[i+1][j+1]
			d := grid[i+1][j]
			if i > 0 {
				m.addTri(a, c, b)
			}
			if i < latSegs-1 {
				m.addTri(a, d, c)
			}
		}
	}
}

// addExtrudedConvexXY extrudes a convex 2D polygon in the XY plane from z0 to z1.
// Points must be ordered counter-clockwise in XY.
func (m *mplgSubmesh) addExtrudedConvexXY(pts []mplgVec2, z0, z1 float64) {
	n := len(pts)
	if n < 3 || z1 <= z0+1e-6 {
		return
	}
	// Ensure CCW winding via signed area.
	area2 := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area2 += pts[i].x*pts[j].y - pts[j].x*pts[i].y
	}
	ordered := pts
	if area2 < 0 {
		ordered = make([]mplgVec2, n)
		for i := 0; i < n; i++ {
			ordered[i] = pts[n-1-i]
		}
	}

	cx, cy := 0.0, 0.0
	minX, maxX := ordered[0].x, ordered[0].x
	minY, maxY := ordered[0].y, ordered[0].y
	for _, p := range ordered {
		cx += p.x
		cy += p.y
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
	cx /= float64(n)
	cy /= float64(n)
	spanX := math.Max(maxX-minX, 1e-4)
	spanY := math.Max(maxY-minY, 1e-4)

	// Side walls.
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0 := mplgVec3{ordered[i].x, ordered[i].y, z1}
		p1 := mplgVec3{ordered[j].x, ordered[j].y, z1}
		p2 := mplgVec3{ordered[j].x, ordered[j].y, z0}
		p3 := mplgVec3{ordered[i].x, ordered[i].y, z0}
		m.addFlatQuad(p0, p3, p2, p1)
	}

	// +Z face.
	cFront := m.addVertex(mplgVec3{cx, cy, z1}, mplgVec3{0, 0, 1}, (cx-minX)/spanX, (cy-minY)/spanY)
	frontIdx := make([]uint32, n)
	for i, p := range ordered {
		frontIdx[i] = m.addVertex(mplgVec3{p.x, p.y, z1}, mplgVec3{0, 0, 1}, (p.x-minX)/spanX, (p.y-minY)/spanY)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.addTri(cFront, frontIdx[i], frontIdx[j])
	}

	// -Z face.
	cBack := m.addVertex(mplgVec3{cx, cy, z0}, mplgVec3{0, 0, -1}, (cx-minX)/spanX, (cy-minY)/spanY)
	backIdx := make([]uint32, n)
	for i, p := range ordered {
		backIdx[i] = m.addVertex(mplgVec3{p.x, p.y, z0}, mplgVec3{0, 0, -1}, (p.x-minX)/spanX, (p.y-minY)/spanY)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.addTri(cBack, backIdx[j], backIdx[i])
	}
}

// mplgMaterials holds the per-material submesh buckets for a plasma weapon.
type mplgMaterials struct {
	hull     *mplgSubmesh
	gunmetal *mplgSubmesh
	copper   *mplgSubmesh
	grip     *mplgSubmesh
	plasma   *mplgSubmesh
	optic    *mplgSubmesh
	accent   *mplgSubmesh
}

func mplgNewMaterials() *mplgMaterials {
	return &mplgMaterials{
		hull:     &mplgSubmesh{},
		gunmetal: &mplgSubmesh{},
		copper:   &mplgSubmesh{},
		grip:     &mplgSubmesh{},
		plasma:   &mplgSubmesh{},
		optic:    &mplgSubmesh{},
		accent:   &mplgSubmesh{},
	}
}

func (ms *mplgMaterials) all() []*mplgSubmesh {
	return []*mplgSubmesh{ms.hull, ms.gunmetal, ms.copper, ms.grip, ms.plasma, ms.optic, ms.accent}
}

type mplgPalette struct {
	hullCol       [3]float32
	hullRough     float32
	hullMetal     float32
	gunmetalCol   [3]float32
	gunmetalRough float32
	gunmetalMetal float32
	copperCol     [3]float32
	copperRough   float32
	copperMetal   float32
	gripCol       [3]float32
	gripRough     float32
	gripMetal     float32
	plasmaCol     [3]float32
	opticCol      [3]float32
	accentCol     [3]float32
	accentRough   float32
	accentMetal   float32
}

func mplgResolveDefaults(opts mplgOptions) (finish string, energy string, optic bool) {
	finish = opts.Finish
	if finish == "" {
		switch opts.Style {
		case "rifle":
			finish = "slate"
		case "pistol":
			finish = "alien"
		case "cannon":
			finish = "white"
		default:
			finish = "slate"
		}
	}
	energy = opts.Energy
	if energy == "" {
		switch opts.Style {
		case "rifle":
			energy = "cyan"
		case "pistol":
			energy = "magenta"
		case "cannon":
			energy = "green"
		default:
			energy = "cyan"
		}
	}
	if opts.OpticSet {
		optic = opts.Optic
	} else {
		optic = opts.Style == "rifle"
	}
	return finish, energy, optic
}

func mplgMakePalette(finish, energy string) mplgPalette {
	p := mplgPalette{
		hullCol:       [3]float32{0.24, 0.28, 0.34},
		hullRough:     0.46,
		hullMetal:     0.18,
		gunmetalCol:   [3]float32{0.14, 0.15, 0.17},
		gunmetalRough: 0.34,
		gunmetalMetal: 0.84,
		copperCol:     [3]float32{0.78, 0.44, 0.24},
		copperRough:   0.26,
		copperMetal:   0.90,
		gripCol:       [3]float32{0.08, 0.085, 0.095},
		gripRough:     0.84,
		gripMetal:     0.04,
		accentCol:     [3]float32{0.56, 0.60, 0.64},
		accentRough:   0.28,
		accentMetal:   0.80,
	}

	switch finish {
	case "white":
		p.hullCol = [3]float32{0.84, 0.86, 0.88}
		p.hullRough = 0.38
		p.hullMetal = 0.12
		p.accentCol = [3]float32{0.86, 0.48, 0.12}
		p.accentRough = 0.36
		p.accentMetal = 0.40
	case "stealth":
		p.hullCol = [3]float32{0.11, 0.12, 0.14}
		p.hullRough = 0.54
		p.hullMetal = 0.22
		p.gunmetalCol = [3]float32{0.09, 0.095, 0.11}
		p.accentCol = [3]float32{0.34, 0.37, 0.42}
	case "alien":
		p.hullCol = [3]float32{0.26, 0.18, 0.42}
		p.hullRough = 0.30
		p.hullMetal = 0.52
		p.gunmetalCol = [3]float32{0.16, 0.15, 0.22}
		p.copperCol = [3]float32{0.68, 0.58, 0.32}
		p.accentCol = [3]float32{0.46, 0.42, 0.62}
	}

	switch energy {
	case "green":
		p.plasmaCol = [3]float32{0.22, 0.96, 0.36}
		p.opticCol = [3]float32{0.35, 0.95, 0.50}
	case "magenta":
		p.plasmaCol = [3]float32{0.96, 0.20, 0.82}
		p.opticCol = [3]float32{0.98, 0.35, 0.72}
	default: // cyan
		p.plasmaCol = [3]float32{0.14, 0.86, 0.98}
		p.opticCol = [3]float32{0.28, 0.92, 1.00}
	}
	return p
}

// mplgAddReflexOptic mounts a sci-fi hooded reflex sight on a top Picatinny rail.
func mplgAddReflexOptic(ms *mplgMaterials, xCenter, yBase, scale float64) {
	s := scale
	// Base clamp block.
	ms.gunmetal.addBox(mplgVec3{xCenter, yBase + 0.008*s, 0}, mplgVec3{0.088 * s, 0.016 * s, 0.032 * s})
	// Side locking thumbscrews.
	for _, dx := range []float64{-0.028 * s, 0.028 * s} {
		ms.accent.addCylinder(
			mplgVec3{xCenter + dx, yBase + 0.008*s, 0.016 * s},
			mplgVec3{xCenter + dx, yBase + 0.008*s, 0.023 * s},
			0.0055*s, 0.0055*s, 10, true, true,
		)
	}
	// Trapezoidal protective armored hood (left wall, right wall, top canopy).
	hoodH := 0.044 * s
	hoodW := 0.020 * s
	for _, side := range []float64{-1, 1} {
		// Angled lower cheek to upper corner.
		ms.hull.addOrientedBox(
			mplgVec3{xCenter, yBase + 0.016*s, side * (hoodW + 0.002*s)},
			mplgVec3{xCenter, yBase + 0.016*s + hoodH*0.85, side * (hoodW * 0.78)},
			0.034*s, 0.0045*s, mplgVec3{1, 0, 0},
		)
	}
	// Top canopy bridge.
	ms.hull.addChamferedPrismX(
		xCenter-0.036*s, xCenter+0.036*s,
		yBase+0.016*s+hoodH*0.88, 0,
		0.0055*s, hoodW*0.88, 0.003*s,
	)
	// Rear emitter housing & holographic lens glass pane.
	ms.gunmetal.addBox(mplgVec3{xCenter - 0.024*s, yBase + 0.022*s, 0}, mplgVec3{0.022 * s, 0.012 * s, 0.024 * s})
	ms.optic.addBox(mplgVec3{xCenter + 0.006*s, yBase + 0.036*s, 0}, mplgVec3{0.004 * s, 0.028 * s, 0.026 * s})
	// Glowing reticle emitter dot on the lens.
	ms.plasma.addEllipsoid(mplgVec3{xCenter + 0.009*s, yBase + 0.036*s, 0}, 0.003*s, 0.003*s, 0.003*s, 6, 8)
}

// mplgAddPicatinnyRail builds a segmented tactical rail along X at yBase.
func mplgAddPicatinnyRail(ms *mplgMaterials, x0, x1, yBase, width float64) {
	length := x1 - x0
	if length <= 0.01 {
		return
	}
	ms.gunmetal.addBox(mplgVec3{(x0 + x1) * 0.5, yBase + 0.0035, 0}, mplgVec3{length, 0.007, width})
	teeth := int(length / 0.013)
	if teeth < 2 {
		teeth = 2
	}
	step := length / float64(teeth)
	for i := 0; i < teeth; i++ {
		tx := x0 + (float64(i)+0.5)*step
		ms.accent.addBox(mplgVec3{tx, yBase + 0.0085, 0}, mplgVec3{step * 0.56, 0.004, width * 1.08})
	}
}

// mplgBuildRifle builds the futuristic FPS Infantry Plasma Assault Rifle (~0.92m long).
func mplgBuildRifle(ms *mplgMaterials, rng *mplgRNG, optic bool) {
	coilCount := 7 + rng.intN(3) // 7..9 ribbed magnetic plasma coils
	shroudLen := 0.34 + rng.rangeF(-0.015, 0.015)

	// 1. Main Receiver Core (X: -0.14 .. +0.16, Y: 0.00 .. 0.11).
	ms.gunmetal.addChamferedPrismX(-0.14, 0.16, 0.055, 0, 0.050, 0.034, 0.010)
	// Upper composite armor side plates wrapping receiver.
	for _, side := range []float64{-1, 1} {
		ms.hull.addExtrudedConvexXY([]mplgVec2{
			{-0.15, 0.022},
			{0.15, 0.018},
			{0.17, 0.072},
			{0.11, 0.105},
			{-0.12, 0.102},
			{-0.16, 0.068},
		}, side*0.030-0.009, side*0.030+0.009)
		// Recessed side heat-exhaust louver slots on receiver.
		for k := 0; k < 4; k++ {
			sx := -0.06 + float64(k)*0.026
			ms.gunmetal.addBox(mplgVec3{sx, 0.064, side * 0.039}, mplgVec3{0.014, 0.022, 0.004})
			ms.copper.addBox(mplgVec3{sx, 0.064, side * 0.038}, mplgVec3{0.006, 0.018, 0.005})
		}
		// Side status glow strip along upper flank.
		ms.plasma.addBox(mplgVec3{0.04, 0.088, side * 0.0395}, mplgVec3{0.085, 0.007, 0.003})
	}
	// Fire selector & charging handle on left side.
	ms.accent.addCylinder(mplgVec3{-0.085, 0.036, 0.038}, mplgVec3{-0.085, 0.036, 0.046}, 0.007, 0.007, 10, true, true)
	ms.accent.addOrientedBox(mplgVec3{-0.085, 0.036, 0.044}, mplgVec3{-0.070, 0.046, 0.044}, 0.004, 0.003, mplgVec3{0, 0, 1})
	ms.accent.addBox(mplgVec3{0.09, 0.082, 0.046}, mplgVec3{0.024, 0.010, 0.018})

	// 2. Chunky Ventilated Forward Shroud (X: +0.15 .. +0.15+shroudLen).
	shroudEnd := 0.15 + shroudLen
	// Inner barrel accelerator tube.
	ms.gunmetal.addCylinder(mplgVec3{0.14, 0.062, 0}, mplgVec3{shroudEnd + 0.06, 0.062, 0}, 0.020, 0.018, 16, true, true)
	// Glowing plasma core conduit visible through shroud vents.
	ms.plasma.addCylinder(mplgVec3{0.15, 0.062, 0}, mplgVec3{shroudEnd + 0.04, 0.062, 0}, 0.013, 0.012, 12, true, true)

	// Upper and lower ventilated composite shroud shells.
	ms.hull.addChamferedPrismX(0.15, shroudEnd, 0.096, 0, 0.018, 0.034, 0.008)
	ms.hull.addChamferedPrismX(0.15, shroudEnd-0.02, 0.026, 0, 0.019, 0.032, 0.008)
	// Side bridge struts & cooling vent louvers along the shroud.
	ventSlots := 6
	ventStep := (shroudLen - 0.05) / float64(ventSlots)
	for i := 0; i < ventSlots; i++ {
		vx := 0.175 + float64(i)*ventStep
		for _, side := range []float64{-1, 1} {
			// Angled hull rib dividing vent windows.
			ms.hull.addOrientedBox(
				mplgVec3{vx, 0.038, side * 0.031},
				mplgVec3{vx + 0.012, 0.088, side * 0.031},
				0.0055, 0.007, mplgVec3{0, 0, 1},
			)
			// Copper heat-sink louver inside each vent bay.
			ms.copper.addBox(mplgVec3{vx + ventStep*0.48, 0.062, side * 0.025}, mplgVec3{ventStep * 0.42, 0.016, 0.006})
		}
	}
	// Forward collar ring and dual-prong flared muzzle crown.
	ms.gunmetal.addChamferedPrismX(shroudEnd-0.015, shroudEnd+0.025, 0.062, 0, 0.038, 0.033, 0.010)
	ms.copper.addTorusRing(mplgVec3{shroudEnd + 0.022, 0.062, 0}, mplgVec3{1, 0, 0}, 0.026, 0.005, 16, 8)
	// Upper and lower magnetic muzzle accelerator prongs.
	for _, dy := range []float64{-0.026, 0.026} {
		ms.gunmetal.addBox(mplgVec3{shroudEnd + 0.058, 0.062 + dy, 0}, mplgVec3{0.068, 0.013, 0.022})
		ms.accent.addBox(mplgVec3{shroudEnd + 0.072, 0.062 + dy*0.72, 0}, mplgVec3{0.044, 0.005, 0.014})
		ms.plasma.addBox(mplgVec3{shroudEnd + 0.055, 0.062 + dy*0.60, 0}, mplgVec3{0.050, 0.004, 0.008})
	}
	// Glowing muzzle inner emitter ring.
	ms.plasma.addTorusRing(mplgVec3{shroudEnd + 0.055, 0.062, 0}, mplgVec3{1, 0, 0}, 0.015, 0.0035, 14, 6)

	// Angled foregrip / handstop beneath shroud.
	ms.grip.addOrientedBox(mplgVec3{0.26, 0.010, 0}, mplgVec3{0.23, -0.065, 0}, 0.015, 0.018, mplgVec3{1, 0, 0})
	ms.accent.addBox(mplgVec3{0.34, 0.004, 0}, mplgVec3{0.030, 0.014, 0.026})

	// 3. Glowing Ribbed Magnetic Plasma Coils along the Top Spine.
	coilStart := 0.06
	coilEnd := shroudEnd - 0.03
	// Recessed dorsal channel trough.
	ms.gunmetal.addBox(mplgVec3{(coilStart + coilEnd) * 0.5, 0.114, 0}, mplgVec3{coilEnd - coilStart + 0.03, 0.012, 0.034})
	// Continuous glowing top plasma accelerator tube.
	ms.plasma.addCylinder(mplgVec3{coilStart, 0.128, 0}, mplgVec3{coilEnd, 0.128, 0}, 0.012, 0.011, 14, true, true)
	// Arched copper & gunmetal containment ribs over the plasma tube.
	coilStep := (coilEnd - coilStart) / float64(coilCount)
	for i := 0; i < coilCount; i++ {
		cx := coilStart + (float64(i)+0.5)*coilStep
		// Copper coil ring hugging the dorsal plasma tube.
		ms.copper.addTorusRing(mplgVec3{cx, 0.128, 0}, mplgVec3{1, 0, 0}, 0.016, 0.0042, 14, 8)
		// Side magnetic yoke brackets anchoring each coil rib.
		for _, side := range []float64{-1, 1} {
			ms.gunmetal.addBox(mplgVec3{cx, 0.122, side * 0.021}, mplgVec3{0.010, 0.018, 0.007})
		}
	}

	// 4. Removable Glowing Energy Cell Pack (canted forward under receiver).
	magTop := mplgVec3{0.075, 0.015, 0}
	magBot := mplgVec3{0.108, -0.145, 0}
	// Beveled magwell collar.
	ms.gunmetal.addBox(mplgVec3{0.075, 0.006, 0}, mplgVec3{0.088, 0.028, 0.056})
	// Main polymer energy cell body.
	ms.hull.addOrientedBox(magTop, magBot, 0.023, 0.034, mplgVec3{1, 0, 0})
	// Bottom rubberized impact bumper.
	ms.grip.addOrientedBox(
		mplgVec3{0.105, -0.132, 0},
		mplgVec3{0.112, -0.162, 0},
		0.026, 0.038, mplgVec3{1, 0, 0},
	)
	// Dual glowing energy level windows on left and right faces of the cell pack.
	for _, side := range []float64{-1, 1} {
		ms.plasma.addOrientedBox(
			mplgVec3{0.081, -0.022, side * 0.0235},
			mplgVec3{0.102, -0.118, side * 0.0235},
			0.004, 0.011, mplgVec3{1, 0, 0},
		)
		// Copper power-coupler rib bands across the cell.
		for _, frac := range []float64{0.25, 0.55, 0.80} {
			rx := magTop.x + (magBot.x-magTop.x)*frac
			ry := magTop.y + (magBot.y-magTop.y)*frac
			ms.copper.addBox(mplgVec3{rx, ry, side * 0.0245}, mplgVec3{0.044, 0.007, 0.004})
		}
	}

	// 5. Pistol Grip, Trigger Guard & Trigger.
	ms.grip.addOrientedBox(
		mplgVec3{-0.068, 0.012, 0},
		mplgVec3{-0.112, -0.125, 0},
		0.018, 0.025, mplgVec3{1, 0, 0},
	)
	// Grip pommel cap.
	ms.accent.addOrientedBox(
		mplgVec3{-0.110, -0.118, 0},
		mplgVec3{-0.116, -0.134, 0},
		0.020, 0.027, mplgVec3{1, 0, 0},
	)
	// Oversized sci-fi trigger guard loop.
	ms.gunmetal.addOrientedBox(mplgVec3{-0.070, -0.042, 0}, mplgVec3{0.022, -0.042, 0}, 0.009, 0.005, mplgVec3{0, 1, 0})
	ms.gunmetal.addOrientedBox(mplgVec3{0.022, -0.042, 0}, mplgVec3{0.030, 0.008, 0}, 0.009, 0.005, mplgVec3{1, 0, 0})
	// Curved trigger blade.
	ms.accent.addOrientedBox(mplgVec3{-0.025, 0.004, 0}, mplgVec3{-0.036, -0.028, 0}, 0.004, 0.005, mplgVec3{1, 0, 0})

	// 6. Armored Skeletonized Shoulder Stock (X: -0.14 .. -0.40).
	// Upper stock boom.
	ms.hull.addChamferedPrismX(-0.39, -0.13, 0.068, 0, 0.022, 0.024, 0.006)
	// Rubberized cheek riser pad.
	ms.grip.addChamferedPrismX(-0.34, -0.18, 0.094, 0, 0.010, 0.020, 0.005)
	// Lower angled stock strut forming a tactical thumbhole frame.
	ms.gunmetal.addOrientedBox(mplgVec3{-0.14, 0.008, 0}, mplgVec3{-0.38, -0.052, 0}, 0.014, 0.014, mplgVec3{0, 1, 0})
	// Vertical stock butt plate core.
	ms.hull.addBox(mplgVec3{-0.392, 0.008, 0}, mplgVec3{0.024, 0.142, 0.040})
	// Ribbed rubber buttpad.
	ms.grip.addBox(mplgVec3{-0.410, 0.008, 0}, mplgVec3{0.016, 0.146, 0.042})
	for k := 0; k < 5; k++ {
		by := -0.048 + float64(k)*0.028
		ms.grip.addBox(mplgVec3{-0.420, by, 0}, mplgVec3{0.006, 0.012, 0.040})
	}
	// Sling swivel loop on stock.
	ms.accent.addTorusRing(mplgVec3{-0.35, -0.045, 0.024}, mplgVec3{0, 0, 1}, 0.011, 0.003, 12, 6)

	// 7. Top Rail & Reflex Optic (optional, default true for rifle).
	mplgAddPicatinnyRail(ms, -0.12, 0.045, 0.105, 0.026)
	if optic {
		mplgAddReflexOptic(ms, -0.04, 0.114, 1.0)
	} else {
		// Low-profile glowing iron sight posts when optic is off.
		ms.gunmetal.addBox(mplgVec3{-0.10, 0.125, 0}, mplgVec3{0.016, 0.022, 0.026})
		ms.plasma.addBox(mplgVec3{-0.10, 0.132, 0}, mplgVec3{0.004, 0.006, 0.006})
		ms.gunmetal.addBox(mplgVec3{shroudEnd - 0.01, 0.126, 0}, mplgVec3{0.014, 0.024, 0.018})
		ms.plasma.addBox(mplgVec3{shroudEnd - 0.01, 0.134, 0}, mplgVec3{0.004, 0.006, 0.004})
	}
}

// mplgBuildPistol builds the sleek alien/sci-fi plasma blaster sidearm (~0.36m long).
func mplgBuildPistol(ms *mplgMaterials, rng *mplgRNG, optic bool) {
	jawSweep := 0.165 + rng.rangeF(-0.008, 0.008)

	// 1. Sculpted Swept Rear Cowl & Receiver Body.
	ms.hull.addExtrudedConvexXY([]mplgVec2{
		{-0.12, 0.028},
		{0.02, 0.018},
		{0.05, 0.072},
		{0.01, 0.115},
		{-0.085, 0.112},
		{-0.135, 0.074},
	}, -0.026, 0.026)

	// Inner dark gunmetal frame chassis beneath cowl.
	ms.gunmetal.addChamferedPrismX(-0.10, 0.045, 0.056, 0, 0.036, 0.021, 0.007)

	// Side organic/alien armor wing plates & cooling gills.
	for _, side := range []float64{-1, 1} {
		ms.hull.addExtrudedConvexXY([]mplgVec2{
			{-0.11, 0.042},
			{0.03, 0.036},
			{0.04, 0.084},
			{-0.06, 0.098},
			{-0.12, 0.070},
		}, side*0.024-0.006, side*0.024+0.006)
		// Three angled alien vent gills per side.
		for k := 0; k < 3; k++ {
			gx := -0.065 + float64(k)*0.024
			ms.copper.addOrientedBox(
				mplgVec3{gx, 0.052, side * 0.0305},
				mplgVec3{gx + 0.010, 0.082, side * 0.0305},
				0.003, 0.0045, mplgVec3{0, 0, 1},
			)
		}
	}

	// 2. Rear Glowing Charge Gauge Strip (visible to wielder on rear slope of cowl).
	ms.gunmetal.addOrientedBox(
		mplgVec3{-0.128, 0.074, 0},
		mplgVec3{-0.092, 0.108, 0},
		0.015, 0.006, mplgVec3{0, 0, 1},
	)
	for seg := 0; seg < 4; seg++ {
		t0 := float64(seg)*0.24 + 0.04
		t1 := t0 + 0.16
		p0 := mplgVec3{-0.128 + 0.036*t0, 0.076 + 0.034*t0, 0}
		p1 := mplgVec3{-0.128 + 0.036*t1, 0.076 + 0.034*t1, 0}
		ms.plasma.addOrientedBox(p0, p1, 0.011, 0.0045, mplgVec3{0, 0, 1})
	}

	// 3. Exposed Glowing Plasma Core Chamber (between cowl and split jaws).
	coreCenter := mplgVec3{0.052, 0.066, 0}
	ms.plasma.addEllipsoid(coreCenter, 0.036, 0.024, 0.020, 12, 16)
	// Twin copper magnetic containment rings orbiting the core chamber.
	ms.copper.addTorusRing(mplgVec3{0.042, 0.066, 0}, mplgVec3{1, 0.18, 0}, 0.026, 0.0038, 16, 8)
	ms.copper.addTorusRing(mplgVec3{0.062, 0.066, 0}, mplgVec3{1, -0.18, 0}, 0.025, 0.0038, 16, 8)
	// Inner plasma beam conduit bridging into the jaw gap.
	ms.plasma.addCylinder(mplgVec3{0.068, 0.066, 0}, mplgVec3{0.04 + jawSweep*0.82, 0.066, 0}, 0.007, 0.004, 10, true, true)

	// 4. Split Curved Emitter Jaws (upper & lower curved alien mandibles).
	// Upper curved emitter jaw.
	ms.hull.addExtrudedConvexXY([]mplgVec2{
		{0.015, 0.095},
		{0.095, 0.118},
		{0.04 + jawSweep, 0.096},
		{0.04 + jawSweep*0.92, 0.082},
		{0.085, 0.094},
		{0.020, 0.082},
	}, -0.020, 0.020)
	// Upper jaw inner gunmetal rail & glowing emitter strip.
	ms.gunmetal.addOrientedBox(mplgVec3{0.045, 0.086, 0}, mplgVec3{0.035 + jawSweep*0.95, 0.082, 0}, 0.012, 0.006, mplgVec3{0, 1, 0})
	ms.plasma.addOrientedBox(mplgVec3{0.062, 0.079, 0}, mplgVec3{0.035 + jawSweep*0.90, 0.078, 0}, 0.006, 0.003, mplgVec3{0, 1, 0})
	// Upper jaw copper accelerator fins.
	for k := 0; k < 3; k++ {
		fx := 0.082 + float64(k)*0.032
		ms.copper.addBox(mplgVec3{fx, 0.098 - float64(k)*0.003, 0}, mplgVec3{0.007, 0.022, 0.044})
	}
	// Upper emitter tip prong.
	ms.accent.addCylinder(
		mplgVec3{0.035 + jawSweep*0.92, 0.088, 0},
		mplgVec3{0.055 + jawSweep, 0.084, 0},
		0.007, 0.0025, 10, true, true,
	)

	// Lower curved emitter jaw.
	ms.hull.addExtrudedConvexXY([]mplgVec2{
		{0.015, 0.038},
		{0.020, 0.050},
		{0.085, 0.038},
		{0.04 + jawSweep*0.90, 0.050},
		{0.04 + jawSweep*0.96, 0.036},
		{0.092, 0.014},
	}, -0.020, 0.020)
	// Lower jaw inner gunmetal rail & glowing emitter strip.
	ms.gunmetal.addOrientedBox(mplgVec3{0.045, 0.046, 0}, mplgVec3{0.035 + jawSweep*0.92, 0.050, 0}, 0.012, 0.006, mplgVec3{0, 1, 0})
	ms.plasma.addOrientedBox(mplgVec3{0.062, 0.053, 0}, mplgVec3{0.035 + jawSweep*0.88, 0.054, 0}, 0.006, 0.003, mplgVec3{0, 1, 0})
	// Lower jaw copper accelerator fins.
	for k := 0; k < 3; k++ {
		fx := 0.082 + float64(k)*0.030
		ms.copper.addBox(mplgVec3{fx, 0.034 + float64(k)*0.003, 0}, mplgVec3{0.007, 0.020, 0.044})
	}
	// Lower emitter tip prong.
	ms.accent.addCylinder(
		mplgVec3{0.035 + jawSweep*0.90, 0.044, 0},
		mplgVec3{0.052 + jawSweep, 0.048, 0},
		0.007, 0.0025, 10, true, true,
	)

	// 5. Ergonomic Raked Grip, Knuckle-Bow Trigger Guard & Heel Battery Cell.
	ms.grip.addOrientedBox(
		mplgVec3{-0.068, 0.024, 0},
		mplgVec3{-0.106, -0.098, 0},
		0.017, 0.024, mplgVec3{1, 0, 0},
	)
	// Grip side ergonomic armor cheek overlays.
	for _, side := range []float64{-1, 1} {
		ms.hull.addOrientedBox(
			mplgVec3{-0.072, 0.008, side * 0.017},
			mplgVec3{-0.100, -0.078, side * 0.017},
			0.004, 0.016, mplgVec3{1, 0, 0},
		)
	}
	// Flared heel battery base with glowing charge ring.
	ms.gunmetal.addOrientedBox(
		mplgVec3{-0.104, -0.094, 0},
		mplgVec3{-0.112, -0.116, 0},
		0.021, 0.029, mplgVec3{1, 0, 0},
	)
	ms.plasma.addBox(mplgVec3{-0.108, -0.104, 0}, mplgVec3{0.052, 0.005, 0.043})

	// Sweeping trigger guard & trigger.
	ms.gunmetal.addOrientedBox(mplgVec3{-0.070, -0.026, 0}, mplgVec3{0.002, -0.026, 0}, 0.008, 0.0045, mplgVec3{0, 1, 0})
	ms.gunmetal.addOrientedBox(mplgVec3{0.002, -0.026, 0}, mplgVec3{0.015, 0.024, 0}, 0.008, 0.0045, mplgVec3{1, 0, 0})
	ms.accent.addOrientedBox(mplgVec3{-0.032, 0.016, 0}, mplgVec3{-0.044, -0.014, 0}, 0.004, 0.005, mplgVec3{1, 0, 0})

	// 6. Optional Micro Reflex Optic on top cowl.
	if optic {
		mplgAddPicatinnyRail(ms, -0.078, 0.005, 0.114, 0.022)
		mplgAddReflexOptic(ms, -0.036, 0.122, 0.78)
	} else {
		// Sleek glowing alien iron sight ridge.
		ms.accent.addBox(mplgVec3{-0.068, 0.118, 0}, mplgVec3{0.024, 0.010, 0.018})
		ms.plasma.addBox(mplgVec3{-0.068, 0.124, 0}, mplgVec3{0.012, 0.004, 0.006})
	}
}

// mplgBuildCannon builds the heavy underslung squad BFG / plasma incinerator cannon (~1.18m long).
func mplgBuildCannon(ms *mplgMaterials, rng *mplgRNG, optic bool) {
	prongLen := 0.44 + rng.rangeF(-0.02, 0.02)

	// 1. Massive Rear Capacitor Housing (X: -0.48 .. +0.10, Y: 0.00 .. 0.24).
	ms.gunmetal.addChamferedPrismX(-0.46, 0.10, 0.115, 0, 0.095, 0.082, 0.020)
	// Heavy armored outer carapace shell.
	ms.hull.addChamferedPrismX(-0.48, 0.06, 0.128, 0, 0.088, 0.094, 0.024)
	// Rear capacitor drum cylinders protruding from the back face.
	for _, dz := range []float64{-0.044, 0.044} {
		ms.gunmetal.addCylinder(mplgVec3{-0.52, 0.118, dz}, mplgVec3{-0.46, 0.118, dz}, 0.032, 0.034, 14, true, true)
		ms.copper.addTorusRing(mplgVec3{-0.495, 0.118, dz}, mplgVec3{1, 0, 0}, 0.034, 0.005, 14, 8)
		ms.plasma.addCylinder(mplgVec3{-0.526, 0.118, dz}, mplgVec3{-0.518, 0.118, dz}, 0.020, 0.020, 12, true, true)
	}
	// Glowing dorsal capacitor core bars & radiator fins.
	for k := 0; k < 5; k++ {
		fx := -0.38 + float64(k)*0.068
		ms.copper.addBox(mplgVec3{fx, 0.222, 0}, mplgVec3{0.016, 0.020, 0.130})
	}
	for _, side := range []float64{-1, 1} {
		ms.plasma.addBox(mplgVec3{-0.22, 0.188, side * 0.096}, mplgVec3{0.26, 0.018, 0.006})
		// Heavy diagonal armor bumper ribs on rear flanks.
		ms.accent.addBox(mplgVec3{-0.42, 0.125, side * 0.098}, mplgVec3{0.032, 0.110, 0.012})
		ms.accent.addBox(mplgVec3{0.02, 0.125, side * 0.098}, mplgVec3{0.032, 0.110, 0.012})
	}
	// Bottom heavy belly skid plate.
	ms.gunmetal.addChamferedPrismX(-0.42, 0.12, 0.014, 0, 0.018, 0.068, 0.008)

	// 2. Twin Side Cryo-Coolant Tanks (symmetrical on left/right flanks).
	tankX0, tankX1 := -0.28, 0.14
	tankY := 0.095
	tankZ := 0.138
	tankR := 0.040
	for _, side := range []float64{-1, 1} {
		tz := side * tankZ
		// Main pressurized coolant canister.
		ms.hull.addCylinder(mplgVec3{tankX0, tankY, tz}, mplgVec3{tankX1, tankY, tz}, tankR, tankR, 16, true, true)
		// Domed endcaps.
		ms.accent.addEllipsoid(mplgVec3{tankX0, tankY, tz}, 0.026, tankR*0.96, tankR*0.96, 8, 12)
		ms.accent.addEllipsoid(mplgVec3{tankX1, tankY, tz}, 0.026, tankR*0.96, tankR*0.96, 8, 12)
		// Titanium clamp bands holding each tank to the hull.
		for _, cx := range []float64{-0.20, 0.06} {
			ms.accent.addTorusRing(mplgVec3{cx, tankY, tz}, mplgVec3{1, 0, 0}, tankR+0.004, 0.007, 16, 8)
			ms.gunmetal.addBox(mplgVec3{cx, tankY, side * 0.100}, mplgVec3{0.024, 0.032, 0.056})
		}
		// Glowing cryo-coolant level sight tube along outer face of each tank.
		ms.plasma.addCylinder(
			mplgVec3{tankX0 + 0.05, tankY, side * (tankZ + tankR - 0.002)},
			mplgVec3{tankX1 - 0.05, tankY, side * (tankZ + tankR - 0.002)},
			0.008, 0.008, 10, true, true,
		)
		// Rigid copper feed pipe routing from tank nose into the forward emitter breech.
		ms.copper.addCylinder(
			mplgVec3{tankX1 + 0.018, tankY, tz},
			mplgVec3{0.18, 0.105, side * 0.068},
			0.010, 0.010, 10, true, true,
		)
	}

	// 3. Forward Rotor Breech & Triple Rotary Emitter Prongs (X: +0.10 .. +0.10+prongLen).
	breechEnd := 0.19
	muzzleX := breechEnd + prongLen
	centerY := 0.115
	// Massive central rotor drum & glowing central core nozzle.
	ms.gunmetal.addCylinder(mplgVec3{0.08, centerY, 0}, mplgVec3{breechEnd, centerY, 0}, 0.086, 0.080, 18, true, true)
	ms.copper.addTorusRing(mplgVec3{0.135, centerY, 0}, mplgVec3{1, 0, 0}, 0.084, 0.008, 18, 8)
	// Central glowing plasma accelerator core barrel running between the 3 prongs.
	ms.plasma.addCylinder(mplgVec3{breechEnd - 0.01, centerY, 0}, mplgVec3{muzzleX - 0.06, centerY, 0}, 0.026, 0.020, 16, true, true)
	// Concentric copper containment coils along the central core.
	for k := 0; k < 4; k++ {
		rx := breechEnd + 0.07 + float64(k)*0.085
		ms.copper.addTorusRing(mplgVec3{rx, centerY, 0}, mplgVec3{1, 0, 0}, 0.036, 0.006, 16, 8)
	}

	// Three rotary plasma emitter prongs arranged at 120-degree intervals (top, bottom-left, bottom-right).
	prongOrbit := 0.064
	for i := 0; i < 3; i++ {
		ang := math.Pi*0.5 + float64(i)*2.0*math.Pi/3.0
		py := centerY + math.Sin(ang)*prongOrbit
		pz := math.Cos(ang) * prongOrbit
		// Main gunmetal emitter barrel.
		ms.gunmetal.addCylinder(mplgVec3{breechEnd - 0.01, py, pz}, mplgVec3{muzzleX, py, pz}, 0.022, 0.018, 14, true, true)
		// Armored hull cowling around the rear half of each prong.
		ms.hull.addCylinder(mplgVec3{breechEnd, py, pz}, mplgVec3{breechEnd + prongLen*0.52, py, pz}, 0.028, 0.025, 10, true, true)
		// Copper cooling collar rings along the exposed forward barrel.
		for _, frac := range []float64{0.62, 0.76, 0.90} {
			cx := breechEnd + prongLen*frac
			ms.copper.addTorusRing(mplgVec3{cx, py, pz}, mplgVec3{1, 0, 0}, 0.022, 0.0045, 12, 8)
		}
		// Flared accelerator nozzle tip.
		ms.accent.addCylinder(mplgVec3{muzzleX - 0.02, py, pz}, mplgVec3{muzzleX + 0.035, py, pz}, 0.020, 0.026, 12, true, true)
		// Glowing inner plasma conduit along each prong.
		inY := centerY + math.Sin(ang)*(prongOrbit-0.020)
		inZ := math.Cos(ang) * (prongOrbit - 0.020)
		ms.plasma.addCylinder(mplgVec3{breechEnd + 0.02, inY, inZ}, mplgVec3{muzzleX + 0.015, inY, inZ}, 0.0065, 0.0055, 8, true, true)
	}

	// Forward stabilizer ring tying all 3 rotary prongs together.
	stabX := breechEnd + prongLen*0.72
	ms.gunmetal.addTorusRing(mplgVec3{stabX, centerY, 0}, mplgVec3{1, 0, 0}, prongOrbit+0.008, 0.011, 18, 8)
	ms.accent.addTorusRing(mplgVec3{stabX + 0.024, centerY, 0}, mplgVec3{1, 0, 0}, prongOrbit+0.008, 0.006, 18, 8)

	// 4. Top Chainsaw Carry Handle (spanning from rear housing to forward breech collar).
	// Rear and front upright stanchions.
	ms.gunmetal.addOrientedBox(mplgVec3{-0.26, 0.215, 0}, mplgVec3{-0.20, 0.315, 0}, 0.016, 0.018, mplgVec3{1, 0, 0})
	ms.gunmetal.addOrientedBox(mplgVec3{0.14, 0.195, 0}, mplgVec3{0.10, 0.315, 0}, 0.016, 0.018, mplgVec3{1, 0, 0})
	// Horizontal tubular carry bar.
	ms.accent.addCylinder(mplgVec3{-0.22, 0.315, 0}, mplgVec3{0.12, 0.315, 0}, 0.018, 0.018, 14, true, true)
	// Ribbed rubberized grip sleeve on the carry bar.
	ms.grip.addCylinder(mplgVec3{-0.16, 0.315, 0}, mplgVec3{0.06, 0.315, 0}, 0.022, 0.022, 14, true, true)
	for k := 0; k < 6; k++ {
		gx := -0.14 + float64(k)*0.036
		ms.grip.addTorusRing(mplgVec3{gx, 0.315, 0}, mplgVec3{1, 0, 0}, 0.022, 0.0035, 12, 6)
	}

	// 5. Underslung Heavy Rear Grip & Handguard Cage.
	ms.grip.addOrientedBox(
		mplgVec3{-0.34, 0.020, 0},
		mplgVec3{-0.39, -0.115, 0},
		0.022, 0.028, mplgVec3{1, 0, 0},
	)
	// Heavy lower handguard cage under the rear grip.
	ms.gunmetal.addOrientedBox(mplgVec3{-0.39, -0.115, 0}, mplgVec3{-0.22, -0.095, 0}, 0.014, 0.008, mplgVec3{0, 1, 0})
	ms.gunmetal.addOrientedBox(mplgVec3{-0.22, -0.095, 0}, mplgVec3{-0.20, 0.015, 0}, 0.014, 0.008, mplgVec3{1, 0, 0})
	// Dual-stage trigger bar.
	ms.accent.addOrientedBox(mplgVec3{-0.28, 0.008, 0}, mplgVec3{-0.295, -0.042, 0}, 0.006, 0.007, mplgVec3{1, 0, 0})

	// 6. Optional Top Targeting Sensor Pod (when -optic=true).
	if optic {
		ms.gunmetal.addBox(mplgVec3{0.10, 0.345, 0.036}, mplgVec3{0.095, 0.048, 0.052})
		ms.hull.addChamferedPrismX(0.048, 0.152, 0.348, 0.036, 0.028, 0.030, 0.008)
		ms.optic.addCylinder(mplgVec3{0.148, 0.348, 0.036}, mplgVec3{0.162, 0.348, 0.036}, 0.016, 0.014, 14, true, true)
		ms.plasma.addTorusRing(mplgVec3{0.158, 0.348, 0.036}, mplgVec3{1, 0, 0}, 0.015, 0.003, 12, 6)
	}
}

func mplgNormalizeAndScale(ms *mplgMaterials, scale float64) ([3]float64, [3]float64) {
	subs := ms.all()
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)

	for _, s := range subs {
		for _, p := range s.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if math.IsInf(minX, 1) {
		return [3]float64{}, [3]float64{}
	}

	cx := (minX + maxX) * 0.5
	cz := (minZ + maxZ) * 0.5
	for _, s := range subs {
		for i := range s.positions {
			p := s.positions[i]
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * scale),
				Y: float32((float64(p.Y) - minY) * scale),
				Z: float32((float64(p.Z) - cz) * scale),
			}
		}
	}

	bMin := [3]float64{(minX - cx) * scale, 0, (minZ - cz) * scale}
	bMax := [3]float64{(maxX - cx) * scale, (maxY - minY) * scale, (maxZ - cz) * scale}
	return bMin, bMax
}

func mplgBuild(opts mplgOptions) (*scenemodel.Built, mplgReport, error) {
	finish, energy, optic := mplgResolveDefaults(opts)
	rng := mplgNewRNG(opts.Seed)
	ms := mplgNewMaterials()

	switch opts.Style {
	case "rifle":
		mplgBuildRifle(ms, rng, optic)
	case "pistol":
		mplgBuildPistol(ms, rng, optic)
	case "cannon":
		mplgBuildCannon(ms, rng, optic)
	default:
		return nil, mplgReport{}, fmt.Errorf("gen mesh plasmagun: unknown style %q", opts.Style)
	}

	bMin, bMax := mplgNormalizeAndScale(ms, opts.Scale)
	pal := mplgMakePalette(finish, energy)

	type mplgMatDef struct {
		sub *mplgSubmesh
		mat scenemodel.Material
	}
	matDefs := []mplgMatDef{
		{
			sub: ms.hull,
			mat: scenemodel.Material{
				Name:      "plasmagun_hull",
				BaseColor: math3d.Vec4{X: pal.hullCol[0], Y: pal.hullCol[1], Z: pal.hullCol[2], W: 1.0},
				Roughness: pal.hullRough,
				Metallic:  pal.hullMetal,
			},
		},
		{
			sub: ms.gunmetal,
			mat: scenemodel.Material{
				Name:      "plasmagun_gunmetal",
				BaseColor: math3d.Vec4{X: pal.gunmetalCol[0], Y: pal.gunmetalCol[1], Z: pal.gunmetalCol[2], W: 1.0},
				Roughness: pal.gunmetalRough,
				Metallic:  pal.gunmetalMetal,
			},
		},
		{
			sub: ms.copper,
			mat: scenemodel.Material{
				Name:      "plasmagun_copper",
				BaseColor: math3d.Vec4{X: pal.copperCol[0], Y: pal.copperCol[1], Z: pal.copperCol[2], W: 1.0},
				Roughness: pal.copperRough,
				Metallic:  pal.copperMetal,
			},
		},
		{
			sub: ms.grip,
			mat: scenemodel.Material{
				Name:      "plasmagun_grip",
				BaseColor: math3d.Vec4{X: pal.gripCol[0], Y: pal.gripCol[1], Z: pal.gripCol[2], W: 1.0},
				Roughness: pal.gripRough,
				Metallic:  pal.gripMetal,
			},
		},
		{
			sub: ms.plasma,
			mat: scenemodel.Material{
				Name:      "plasmagun_plasma",
				BaseColor: math3d.Vec4{X: pal.plasmaCol[0], Y: pal.plasmaCol[1], Z: pal.plasmaCol[2], W: 1.0},
				Emissive:  math3d.Vec3{X: pal.plasmaCol[0] * 2.2, Y: pal.plasmaCol[1] * 2.2, Z: pal.plasmaCol[2] * 2.2},
				Roughness: 0.14,
				Metallic:  0.08,
			},
		},
		{
			sub: ms.optic,
			mat: scenemodel.Material{
				Name:      "plasmagun_optic",
				BaseColor: math3d.Vec4{X: pal.opticCol[0], Y: pal.opticCol[1], Z: pal.opticCol[2], W: 1.0},
				Emissive:  math3d.Vec3{X: pal.opticCol[0] * 1.1, Y: pal.opticCol[1] * 1.1, Z: pal.opticCol[2] * 1.1},
				Roughness: 0.08,
				Metallic:  0.15,
			},
		},
		{
			sub: ms.accent,
			mat: scenemodel.Material{
				Name:      "plasmagun_accent",
				BaseColor: math3d.Vec4{X: pal.accentCol[0], Y: pal.accentCol[1], Z: pal.accentCol[2], W: 1.0},
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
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
	node := scene3d.NewNode("plasmagun")
	if err := root.AddChild(node); err != nil {
		return nil, mplgReport{}, fmt.Errorf("gen mesh plasmagun: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"plasmagun": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "plasmagun",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mplgReport{
		Style:     opts.Style,
		Finish:    finish,
		Energy:    energy,
		Scale:     opts.Scale,
		Optic:     optic,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mplgWriteGLB(outPath string, opts mplgOptions) (mplgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mplgReport{}, errors.New("gen mesh plasmagun: output path is required")
	}

	built, rep, err := mplgBuild(opts)
	if err != nil {
		return mplgReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mplgReport{}, fmt.Errorf("gen mesh plasmagun: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mplgReport{}, fmt.Errorf("gen mesh plasmagun: mkdir: %w", err)
	}
	if err := mplgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mplgReport{}, fmt.Errorf("gen mesh plasmagun: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mplgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshplasmagun-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
