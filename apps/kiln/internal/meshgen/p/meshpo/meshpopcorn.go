package meshpo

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
	mpcrDefaultPreset  = "cart"
	mpcrDefaultScale   = 1.0
	mpcrDefaultLit     = true
	mpcrDefaultBuckets = 2
	mpcrDefaultColor   = "red"
	mpcrDefaultSeed    = int64(1)
	mpcrMinBuckets     = 0
	mpcrMaxBuckets     = 5
)

var MeshpopcornCommand = &clikit.Command{
	Name:    "meshpopcorn",
	Summary: "Generate procedural vintage popcorn carts, cinema poppers, cotton-candy carts, and striped popcorn bucket GLBs (cart, cinema, tabletop, cottoncandy, fairground, buckets)",
	Define:  mpcrPopDefine,
}

type mpcrOptions struct {
	Preset  string
	Scale   float64
	Lit     bool
	Buckets int
	Color   string
	Seed    int64
}

type mpcrReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Lit       bool       `json:"lit"`
	Buckets   int        `json:"buckets"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mpcrPopResult struct {
	clikit.Result
	mpcrReport
}

func mpcrPopDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		lit     bool
		buckets int
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mpcrDefaultPreset, "popcorn prop `style`: cart, cinema, tabletop, cottoncandy, fairground, or buckets; kiln gen mesh cottoncandy is the full version of cottoncandy")
	fs.Float64Var(&scale, "scale", mpcrDefaultScale, "uniform overall `scale` multiplier (> 0)")
	fs.BoolVar(&lit, "lit", mpcrDefaultLit, "include warm interior heating lamp and backlit marquee glow")
	fs.IntVar(&buckets, "buckets", mpcrDefaultBuckets, "number of striped popcorn boxes or cones on side tray (0..5)")
	fs.StringVar(&color, "color", mpcrDefaultColor, "enamel paint `color` theme: red, black, gold, pink, or blue")
	fs.Int64Var(&seed, "seed", mpcrDefaultSeed, "deterministic PRNG `seed` for popcorn mound and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh popcorn takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh popcorn needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "cart", "cinema", "tabletop", "cottoncandy", "fairground", "buckets":
		default:
			return clikit.Usagef("-style must be cart, cinema, tabletop, cottoncandy, fairground, or buckets, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if buckets < mpcrMinBuckets || buckets > mpcrMaxBuckets {
			return clikit.Usagef("-buckets must be in [%d, %d], got %d", mpcrMinBuckets, mpcrMaxBuckets, buckets)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "red", "black", "gold", "pink", "blue":
		default:
			return clikit.Usagef("-color must be red, black, gold, pink, or blue, got %q", color)
		}

		opts := mpcrOptions{
			Preset:  preset,
			Scale:   scale,
			Lit:     lit,
			Buckets: buckets,
			Color:   color,
			Seed:    seed,
		}

		rep, err := mpcrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpcrPopResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpopcorn"},
			mpcrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, lit=%t, buckets=%d, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Lit, rep.Buckets, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ============================================================================
// Deterministic PRNG
// ============================================================================

type mpcrRNG struct {
	state uint64
}

func mpcrNewRNG(seed int64) *mpcrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mpcrRNG{state: s}
}

func (r *mpcrRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mpcrRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mpcrRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// ============================================================================
// Geometry buffers & primitives
// ============================================================================

type mpcrVec3 struct {
	x, y, z float64
}

func mpcrAdd(a, b mpcrVec3) mpcrVec3            { return mpcrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mpcrSub(a, b mpcrVec3) mpcrVec3            { return mpcrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mpcrScaleV(a mpcrVec3, s float64) mpcrVec3 { return mpcrVec3{a.x * s, a.y * s, a.z * s} }
func mpcrDot(a, b mpcrVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func mpcrCross(a, b mpcrVec3) mpcrVec3 {
	return mpcrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mpcrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mpcrNormalizeV(v mpcrVec3) mpcrVec3 {
	nx, ny, nz := mpcrNormalize3(v.x, v.y, v.z)
	return mpcrVec3{nx, ny, nz}
}

func mpcrRotateXYZ(v mpcrVec3, rx, ry, rz float64) mpcrVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mpcrVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mpcrVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mpcrVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

type mpcrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mpcrSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mpcrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpcrSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mpcrSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mpcrSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mpcrSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	type faceSpec struct {
		n mpcrVec3
		c [4]mpcrVec3
	}
	faces := [6]faceSpec{
		{mpcrVec3{0, 0, 1}, [4]mpcrVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{mpcrVec3{0, 0, -1}, [4]mpcrVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{mpcrVec3{1, 0, 0}, [4]mpcrVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{mpcrVec3{-1, 0, 0}, [4]mpcrVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{mpcrVec3{0, 1, 0}, [4]mpcrVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{mpcrVec3{0, -1, 0}, [4]mpcrVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rn := mpcrRotateXYZ(f.n, rx, ry, rz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			rp := mpcrRotateXYZ(f.c[i], rx, ry, rz)
			idx[i] = m.addVertex(cx+rp.x, cy+rp.y, cz+rp.z, rn.x, rn.y, rn.z, uvs[i][0], uvs[i][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func (m *mpcrSubmesh) addCylinder(x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, capBottom, capTop bool) {
	if segs < 6 {
		segs = 6
	}
	p0 := mpcrVec3{x0, y0, z0}
	p1 := mpcrVec3{x1, y1, z1}
	axis := mpcrSub(p1, p0)
	length := math.Sqrt(mpcrDot(axis, axis))
	if length < 1e-9 {
		return
	}
	dir := mpcrScaleV(axis, 1.0/length)
	ref := mpcrVec3{0, 1, 0}
	if math.Abs(mpcrDot(dir, ref)) > 0.95 {
		ref = mpcrVec3{1, 0, 0}
	}
	uAxis := mpcrNormalizeV(mpcrCross(ref, dir))
	vAxis := mpcrNormalizeV(mpcrCross(dir, uAxis))

	slope := (r0 - r1) / length
	botRing := make([]uint32, segs+1)
	topRing := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mpcrAdd(mpcrScaleV(uAxis, ca), mpcrScaleV(vAxis, sa))
		nrm := mpcrNormalizeV(mpcrAdd(radial, mpcrScaleV(dir, slope)))
		bp := mpcrAdd(p0, mpcrScaleV(radial, r0))
		tp := mpcrAdd(p1, mpcrScaleV(radial, r1))
		botRing[i] = m.addVertex(bp.x, bp.y, bp.z, nrm.x, nrm.y, nrm.z, u, 0)
		topRing[i] = m.addVertex(tp.x, tp.y, tp.z, nrm.x, nrm.y, nrm.z, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(botRing[i], botRing[i+1], topRing[i+1], topRing[i])
	}

	if capBottom && r0 > 1e-6 {
		negDir := mpcrScaleV(dir, -1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, negDir.x, negDir.y, negDir.z, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mpcrAdd(mpcrScaleV(uAxis, ca), mpcrScaleV(vAxis, sa))
			bp := mpcrAdd(p0, mpcrScaleV(radial, r0))
			ring[i] = m.addVertex(bp.x, bp.y, bp.z, negDir.x, negDir.y, negDir.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[(i+1)%segs], ring[i])
		}
	}

	if capTop && r1 > 1e-6 {
		cIdx := m.addVertex(p1.x, p1.y, p1.z, dir.x, dir.y, dir.z, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mpcrAdd(mpcrScaleV(uAxis, ca), mpcrScaleV(vAxis, sa))
			tp := mpcrAdd(p1, mpcrScaleV(radial, r1))
			ring[i] = m.addVertex(tp.x, tp.y, tp.z, dir.x, dir.y, dir.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[i], ring[(i+1)%segs])
		}
	}
}

func (m *mpcrSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, axis string) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			// Local torus around Y axis.
			lx := r * ct
			ly := minorR * sp
			lz := r * st
			nx := cp * ct
			ny := sp
			nz := cp * st
			var px, py, pz, rnx, rny, rnz float64
			switch axis {
			case "x":
				px, py, pz = ly, lx, lz
				rnx, rny, rnz = ny, nx, nz
			case "z":
				px, py, pz = lx, lz, ly
				rnx, rny, rnz = nx, nz, ny
			default:
				px, py, pz = lx, ly, lz
				rnx, rny, rnz = nx, ny, nz
			}
			grid[i][j] = m.addVertex(cx+px, cy+py, cz+pz, rnx, rny, rnz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func (m *mpcrSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	m.addDomeRange(cx, cy, cz, rx, ry, rz, rings, segs, -math.Pi*0.5, math.Pi*0.5)
}

func (m *mpcrSubmesh) addHemisphere(cx, cy, cz, rx, ry, rz float64, rings, segs int, upper bool) {
	if upper {
		m.addDomeRange(cx, cy, cz, rx, ry, rz, rings, segs, 0, math.Pi*0.5)
	} else {
		m.addDomeRange(cx, cy, cz, rx, ry, rz, rings, segs, -math.Pi*0.5, 0)
	}
}

func (m *mpcrSubmesh) addDomeRange(cx, cy, cz, rx, ry, rz float64, rings, segs int, latMin, latMax float64) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	grid := make([][]uint32, rings+1)
	for i := 0; i <= rings; i++ {
		v := float64(i) / float64(rings)
		lat := latMin + v*(latMax-latMin)
		clat, slat := math.Cos(lat), math.Sin(lat)
		grid[i] = make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			lon := u * 2.0 * math.Pi
			clon, slon := math.Cos(lon), math.Sin(lon)
			nx := clat * clon
			ny := slat
			nz := clat * slon
			grid[i][j] = m.addVertex(cx+rx*nx, cy+ry*ny, cz+rz*nz, nx/math.Max(rx, 1e-4), ny/math.Max(ry, 1e-4), nz/math.Max(rz, 1e-4), u, v)
		}
	}
	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// ============================================================================
// Multi-material mesh assembly
// ============================================================================

type mpcrMeshSet struct {
	enamel      *mpcrSubmesh
	brass       *mpcrSubmesh
	glass       *mpcrSubmesh
	steel       *mpcrSubmesh
	popcorn     *mpcrSubmesh
	rubber      *mpcrSubmesh
	stripeRed   *mpcrSubmesh
	stripeWhite *mpcrSubmesh
	lamp        *mpcrSubmesh
}

func mpcrNewMeshSet() *mpcrMeshSet {
	return &mpcrMeshSet{
		enamel:      &mpcrSubmesh{},
		brass:       &mpcrSubmesh{},
		glass:       &mpcrSubmesh{},
		steel:       &mpcrSubmesh{},
		popcorn:     &mpcrSubmesh{},
		rubber:      &mpcrSubmesh{},
		stripeRed:   &mpcrSubmesh{},
		stripeWhite: &mpcrSubmesh{},
		lamp:        &mpcrSubmesh{},
	}
}

func (ms *mpcrMeshSet) all() []*mpcrSubmesh {
	return []*mpcrSubmesh{
		ms.enamel, ms.brass, ms.glass, ms.steel, ms.popcorn,
		ms.rubber, ms.stripeRed, ms.stripeWhite, ms.lamp,
	}
}

func (ms *mpcrMeshSet) addSpokedWheel(cx, cy, cz, radius, tireR float64, spokes int) {
	if spokes < 6 {
		spokes = 6
	}
	// Outer rubber tire and inner steel rim around Z axis (wheel rolls along X).
	ms.rubber.addTorus(cx, cy, cz, radius-tireR, tireR, 24, 10, "z")
	ms.steel.addTorus(cx, cy, cz, radius-tireR*1.65, tireR*0.55, 24, 8, "z")
	// Brass hub & hubcap.
	ms.brass.addCylinder(cx, cy, cz-0.025, cx, cy, cz+0.025, 0.036, 0.036, 12, true, true)
	ms.brass.addSphere(cx, cy, cz+0.025, 0.024, 0.024, 0.014, 6, 10)
	ms.brass.addSphere(cx, cy, cz-0.025, 0.024, 0.024, 0.014, 6, 10)
	// Radiating steel spokes.
	rimR := radius - tireR*1.65
	for i := 0; i < spokes; i++ {
		ang := float64(i) / float64(spokes) * 2.0 * math.Pi
		sx := cx + math.Cos(ang)*rimR
		sy := cy + math.Sin(ang)*rimR
		ms.steel.addCylinder(cx, cy, cz, sx, sy, cz, 0.0055, 0.0055, 6, false, false)
	}
}

func (ms *mpcrMeshSet) addPopcornMound(cx, yBase, cz, rx, ry, rz float64, count int, rng *mpcrRNG) {
	// Base mound core so there are no gaps between kernels.
	ms.popcorn.addHemisphere(cx, yBase, cz, rx*0.92, ry*0.72, rz*0.92, 6, 12, true)
	for i := 0; i < count; i++ {
		ang := rng.rangeF(0, 2.0*math.Pi)
		rad := math.Sqrt(rng.float64())
		px := cx + math.Cos(ang)*rx*rad*0.92
		pz := cz + math.Sin(ang)*rz*rad*0.92
		domeY := math.Sqrt(math.Max(0, 1.0-rad*rad)) * ry
		py := yBase + domeY*rng.rangeF(0.65, 1.05) + 0.012
		kr := rng.rangeF(0.014, 0.028)
		ms.popcorn.addSphere(px, py, pz, kr*rng.rangeF(0.85, 1.25), kr*rng.rangeF(0.8, 1.2), kr*rng.rangeF(0.85, 1.25), 4, 6)
	}
}

func (ms *mpcrMeshSet) addKettle(cx, yTop, cz, radius, height float64) {
	kettleCy := yTop - height*0.5 - 0.06
	// Twin stainless hanger rods from cabinet ceiling.
	ms.steel.addCylinder(cx-radius*0.75, yTop, cz, cx-radius*0.75, kettleCy+height*0.35, cz, 0.008, 0.008, 8, true, true)
	ms.steel.addCylinder(cx+radius*0.75, yTop, cz, cx+radius*0.75, kettleCy+height*0.35, cz, 0.008, 0.008, 8, true, true)
	// Horizontal crossbar yoke.
	ms.brass.addCylinder(cx-radius*0.95, kettleCy+height*0.35, cz, cx+radius*0.95, kettleCy+height*0.35, cz, 0.010, 0.010, 8, true, true)
	// Kettle body (tapered stainless pot).
	ms.steel.addCylinder(cx, kettleCy-height*0.5, cz, cx, kettleCy+height*0.42, cz, radius*0.76, radius, 16, true, true)
	// Rolled lip torus.
	ms.brass.addTorus(cx, kettleCy+height*0.42, cz, radius, 0.009, 16, 6, "y")
	// Hinged dome lid slightly tilted open.
	ms.steel.addHemisphere(cx, kettleCy+height*0.43, cz, radius*0.96, height*0.24, radius*0.96, 5, 14, true)
	// Lid knob.
	ms.brass.addSphere(cx, kettleCy+height*0.68, cz, 0.016, 0.016, 0.016, 5, 8)
	// Side tilting crank arm and rubber grip.
	ms.steel.addCylinder(cx+radius*0.95, kettleCy+height*0.35, cz, cx+radius*1.45, kettleCy+height*0.18, cz+0.04, 0.007, 0.007, 6, true, true)
	ms.rubber.addCylinder(cx+radius*1.42, kettleCy+height*0.19, cz+0.04, cx+radius*1.65, kettleCy+height*0.19, cz+0.04, 0.013, 0.013, 8, true, true)
}

func (ms *mpcrMeshSet) addPopcornBucket(cx, yBase, cz, rBot, rTop, height, yaw float64, rng *mpcrRNG) {
	stripes := 12
	for i := 0; i < stripes; i++ {
		sub := ms.stripeRed
		if i%2 == 1 {
			sub = ms.stripeWhite
		}
		a0 := yaw + float64(i)/float64(stripes)*2.0*math.Pi
		a1 := yaw + float64(i+1)/float64(stripes)*2.0*math.Pi
		am := 0.5 * (a0 + a1)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		nx, nz := math.Cos(am), math.Sin(am)

		v0 := sub.addVertex(cx+rBot*c0, yBase, cz+rBot*s0, nx, 0.1, nz, 0, 0)
		v1 := sub.addVertex(cx+rBot*c1, yBase, cz+rBot*s1, nx, 0.1, nz, 1, 0)
		v2 := sub.addVertex(cx+rTop*c1, yBase+height, cz+rTop*s1, nx, 0.1, nz, 1, 1)
		v3 := sub.addVertex(cx+rTop*c0, yBase+height, cz+rTop*s0, nx, 0.1, nz, 0, 1)
		sub.addQuad(v0, v3, v2, v1)
	}
	// Bottom disc and white rim lip.
	ms.stripeWhite.addCylinder(cx, yBase, cz, cx, yBase+0.008, cz, rBot, rBot, 12, true, true)
	ms.stripeWhite.addTorus(cx, yBase+height, cz, rTop, 0.006, 16, 6, "y")
	// Overflowing popcorn crown.
	ms.addPopcornMound(cx, yBase+height-0.01, cz, rTop*0.95, rTop*0.72, rTop*0.95, 14, rng)
}

func (ms *mpcrMeshSet) addGlassCabinet(cx, yBase, cz, w, h, d float64, lit bool, doubleKettle bool, rng *mpcrRNG) {
	postR := 0.018
	hw, hd := w*0.5, d*0.5
	// Stainless warming deck floor.
	ms.steel.addBox(cx, yBase+0.015, cz, w-0.03, 0.03, d-0.03)
	// Bottom & top enamel perimeter trim rails.
	ms.enamel.addBox(cx, yBase+0.025, cz+hd-0.014, w, 0.05, 0.028)
	ms.enamel.addBox(cx, yBase+0.025, cz-hd+0.014, w, 0.05, 0.028)
	ms.enamel.addBox(cx-hw+0.014, yBase+0.025, cz, 0.028, 0.05, d)
	ms.enamel.addBox(cx+hw-0.014, yBase+0.025, cz, 0.028, 0.05, d)

	ms.enamel.addBox(cx, yBase+h-0.025, cz+hd-0.014, w, 0.05, 0.028)
	ms.enamel.addBox(cx, yBase+h-0.025, cz-hd+0.014, w, 0.05, 0.028)
	ms.enamel.addBox(cx-hw+0.014, yBase+h-0.025, cz, 0.028, 0.05, d)
	ms.enamel.addBox(cx+hw-0.014, yBase+h-0.025, cz, 0.028, 0.05, d)

	// Four gilded brass corner posts.
	corners := [4][2]float64{
		{cx - hw + postR, cz - hd + postR},
		{cx + hw - postR, cz - hd + postR},
		{cx + hw - postR, cz + hd - postR},
		{cx - hw + postR, cz + hd - postR},
	}
	for _, c := range corners {
		ms.brass.addCylinder(c[0], yBase, c[1], c[0], yBase+h, c[1], postR, postR, 10, true, true)
	}

	// Crystal-clear glass panes on all four walls.
	paneT := 0.008
	paneH := h - 0.10
	paneY := yBase + h*0.5
	ms.glass.addBox(cx, paneY, cz+hd-0.014, w-0.06, paneH, paneT)
	ms.glass.addBox(cx, paneY, cz-hd+0.014, w-0.06, paneH, paneT)
	ms.glass.addBox(cx-hw+0.014, paneY, cz, paneT, paneH, d-0.06)
	ms.glass.addBox(cx+hw-0.014, paneY, cz, paneT, paneH, d-0.06)

	// Suspended stainless popping kettle(s).
	if doubleKettle {
		ms.addKettle(cx-w*0.22, yBase+h-0.03, cz, math.Min(w, d)*0.18, h*0.24)
		ms.addKettle(cx+w*0.22, yBase+h-0.03, cz, math.Min(w, d)*0.18, h*0.24)
		ms.addPopcornMound(cx-w*0.18, yBase+0.03, cz, w*0.28, h*0.26, d*0.38, 34, rng)
		ms.addPopcornMound(cx+w*0.18, yBase+0.03, cz, w*0.28, h*0.24, d*0.38, 34, rng)
	} else {
		kr := math.Min(w, d) * 0.22
		ms.addKettle(cx, yBase+h-0.03, cz, kr, h*0.24)
		ms.addPopcornMound(cx, yBase+0.03, cz, w*0.40, h*0.28, d*0.38, 44, rng)
	}

	// Interior warm heating lamp fixture & bulb.
	if lit {
		ms.brass.addCylinder(cx-w*0.28, yBase+h-0.03, cz-d*0.22, cx-w*0.28, yBase+h-0.08, cz-d*0.22, 0.022, 0.032, 10, true, true)
		ms.lamp.addSphere(cx-w*0.28, yBase+h-0.10, cz-d*0.22, 0.028, 0.034, 0.028, 6, 10)
		if doubleKettle {
			ms.brass.addCylinder(cx+w*0.28, yBase+h-0.03, cz-d*0.22, cx+w*0.28, yBase+h-0.08, cz-d*0.22, 0.022, 0.032, 10, true, true)
			ms.lamp.addSphere(cx+w*0.28, yBase+h-0.10, cz-d*0.22, 0.028, 0.034, 0.028, 6, 10)
		}
	}
}

func (ms *mpcrMeshSet) addScallopedRoof(cx, yBase, cz, w, d, h float64, lit bool) {
	// Main marquee cornice box.
	ms.enamel.addBox(cx, yBase+h*0.35, cz, w+0.06, h*0.70, d+0.06)
	// Stepped crown cap.
	ms.enamel.addBox(cx, yBase+h*0.80, cz, w-0.04, h*0.26, d-0.04)
	// Brass ridge trim & central spire finial.
	ms.brass.addBox(cx, yBase+h*0.70, cz, w+0.08, 0.018, d+0.08)
	ms.brass.addCylinder(cx, yBase+h*0.92, cz, cx, yBase+h*1.32, cz, 0.024, 0.004, 10, true, true)
	ms.brass.addSphere(cx, yBase+h*1.12, cz, 0.026, 0.026, 0.026, 6, 10)

	// Corner brass finial orbs.
	hw, hd := (w+0.04)*0.5, (d+0.04)*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ms.brass.addSphere(cx+sx*hw, yBase+h*0.74, cz+sz*hd, 0.022, 0.028, 0.022, 5, 8)
		}
	}

	// Scalloped hanging valance along front & back edges.
	scallops := 7
	stepX := (w + 0.04) / float64(scallops)
	for i := 0; i < scallops; i++ {
		sx := cx - (w+0.04)*0.5 + (float64(i)+0.5)*stepX
		sub := ms.brass
		if i%2 == 0 {
			sub = ms.enamel
		}
		sub.addSphere(sx, yBase-0.005, cz+hd, stepX*0.44, 0.028, 0.014, 4, 8)
		sub.addSphere(sx, yBase-0.005, cz-hd, stepX*0.44, 0.028, 0.014, 4, 8)
	}

	// Backlit marquee sign panels on front and rear faces.
	signTarget := ms.stripeWhite
	if lit {
		signTarget = ms.lamp
	}
	signTarget.addBox(cx, yBase+h*0.36, cz+hd+0.014, w*0.74, h*0.42, 0.012)
	signTarget.addBox(cx, yBase+h*0.36, cz-hd-0.014, w*0.74, h*0.42, 0.012)
	ms.brass.addBox(cx, yBase+h*0.36, cz+hd+0.008, w*0.78, h*0.48, 0.010)
	ms.brass.addBox(cx, yBase+h*0.36, cz-hd-0.008, w*0.78, h*0.48, 0.010)
}

func (ms *mpcrMeshSet) addSideShelfBuckets(xCenter, ySurface, zCenter, trayW, trayD float64, count int, rng *mpcrRNG) {
	if count <= 0 {
		return
	}
	for i := 0; i < count; i++ {
		frac := 0.5
		if count > 1 {
			frac = float64(i) / float64(count-1)
		}
		pz := zCenter - trayD*0.36 + frac*trayD*0.72
		px := xCenter + rng.rangeF(-trayW*0.14, trayW*0.14)
		bH := rng.rangeF(0.14, 0.18)
		rBot := rng.rangeF(0.038, 0.046)
		rTop := rBot * 1.32
		yaw := rng.rangeF(0, math.Pi)
		ms.addPopcornBucket(px, ySurface, pz, rBot, rTop, bH, yaw, rng)
	}
}

// ============================================================================
// Preset builders
// ============================================================================

func mpcrBuildCart(ms *mpcrMeshSet, opts mpcrOptions, rng *mpcrRNG) {
	wheelR := 0.33
	// Twin large spoked bicycle wheels on left side.
	ms.addSpokedWheel(-0.20, wheelR, 0.34, wheelR, 0.026, 14)
	ms.addSpokedWheel(-0.20, wheelR, -0.34, wheelR, 0.026, 14)
	// Steel axle.
	ms.steel.addCylinder(-0.20, wheelR, -0.37, -0.20, wheelR, 0.37, 0.016, 0.016, 10, true, true)

	// Right-side twin support legs with rubber feet.
	for _, sz := range []float64{-0.26, 0.26} {
		ms.brass.addCylinder(0.32, 0.03, sz, 0.32, 0.38, sz, 0.018, 0.018, 10, true, true)
		ms.rubber.addCylinder(0.32, 0.0, sz, 0.32, 0.035, sz, 0.028, 0.024, 10, true, true)
	}
	// Undercarriage frame rails.
	ms.enamel.addBox(0.06, 0.36, 0, 0.72, 0.05, 0.56)

	// Lower enameled steel storage cabinet.
	ms.enamel.addBox(0.04, 0.65, 0, 0.72, 0.54, 0.56)
	// Brass decorative panel trim & cabinet door handle.
	ms.brass.addBox(0.04, 0.65, 0.285, 0.58, 0.40, 0.012)
	ms.enamel.addBox(0.04, 0.65, 0.292, 0.52, 0.34, 0.010)
	ms.brass.addBox(0.04, 0.65, -0.285, 0.58, 0.40, 0.012)
	ms.enamel.addBox(0.04, 0.65, -0.292, 0.52, 0.34, 0.010)
	ms.brass.addSphere(0.24, 0.66, 0.305, 0.016, 0.016, 0.016, 5, 8)

	// Front push handle on right side.
	for _, sz := range []float64{-0.22, 0.22} {
		ms.brass.addCylinder(0.40, 0.88, sz, 0.62, 0.98, sz, 0.013, 0.013, 8, true, true)
	}
	ms.rubber.addCylinder(0.62, 0.98, -0.25, 0.62, 0.98, 0.25, 0.020, 0.020, 10, true, true)

	// Side serving shelf & striped popcorn buckets.
	ms.enamel.addBox(0.49, 0.89, 0, 0.24, 0.028, 0.54)
	ms.brass.addBox(0.49, 0.908, 0, 0.25, 0.010, 0.55)
	// Angled support brackets under shelf.
	for _, sz := range []float64{-0.20, 0.20} {
		ms.brass.addCylinder(0.40, 0.74, sz, 0.56, 0.88, sz, 0.009, 0.009, 6, true, true)
	}
	ms.addSideShelfBuckets(0.50, 0.913, 0, 0.18, 0.46, opts.Buckets, rng)

	// Upper glass popping showcase.
	ms.addGlassCabinet(0.04, 0.92, 0, 0.68, 0.68, 0.54, opts.Lit, false, rng)

	// Scalloped marquee roof.
	ms.addScallopedRoof(0.04, 1.60, 0, 0.72, 0.58, 0.22, opts.Lit)
}

func mpcrBuildCinema(ms *mpcrMeshSet, opts mpcrOptions, rng *mpcrRNG) {
	// Countertop rubber feet.
	for _, sx := range []float64{-0.46, 0.46} {
		for _, sz := range []float64{-0.24, 0.24} {
			ms.rubber.addCylinder(sx, 0.0, sz, sx, 0.025, sz, 0.026, 0.022, 10, true, true)
		}
	}
	// Heavy stainless-steel base plinth with enamel accent band.
	ms.steel.addBox(0, 0.11, 0, 1.04, 0.17, 0.58)
	ms.enamel.addBox(0, 0.11, 0.292, 0.96, 0.09, 0.012)
	// Crumb drawer pulls and control toggles.
	ms.brass.addCylinder(-0.24, 0.11, 0.305, -0.10, 0.11, 0.305, 0.009, 0.009, 8, true, true)
	ms.brass.addCylinder(0.10, 0.11, 0.305, 0.24, 0.11, 0.305, 0.009, 0.009, 8, true, true)

	// Wide double-kettle glass popping chamber.
	ms.addGlassCabinet(0, 0.195, 0, 1.00, 0.66, 0.56, opts.Lit, true, rng)

	// Tall glowing "POPCORN" cinema marquee header box.
	ms.enamel.addBox(0, 0.96, 0, 1.06, 0.21, 0.60)
	ms.brass.addBox(0, 0.86, 0, 1.08, 0.022, 0.62)
	ms.brass.addBox(0, 1.065, 0, 1.08, 0.022, 0.62)
	signMat := ms.stripeWhite
	if opts.Lit {
		signMat = ms.lamp
	}
	signMat.addBox(0, 0.96, 0.306, 0.88, 0.13, 0.012)
	signMat.addBox(0, 0.96, -0.306, 0.88, 0.13, 0.012)

	// Side stainless concession tray with striped popcorn buckets.
	if opts.Buckets > 0 {
		ms.steel.addBox(0.70, 0.02, 0, 0.30, 0.024, 0.52)
		ms.brass.addBox(0.70, 0.036, 0, 0.31, 0.008, 0.53)
		ms.addSideShelfBuckets(0.70, 0.040, 0, 0.22, 0.44, opts.Buckets, rng)
	}
}

func mpcrBuildTabletop(ms *mpcrMeshSet, opts mpcrOptions, rng *mpcrRNG) {
	// Rubber feet.
	for _, sx := range []float64{-0.18, 0.18} {
		for _, sz := range []float64{-0.15, 0.15} {
			ms.rubber.addCylinder(sx, 0.0, sz, sx, 0.018, sz, 0.018, 0.015, 8, true, true)
		}
	}
	// Compact retro enameled base.
	ms.enamel.addBox(0, 0.08, 0, 0.42, 0.125, 0.36)
	ms.steel.addBox(0, 0.08, 0.184, 0.22, 0.06, 0.010)
	ms.brass.addSphere(-0.14, 0.08, 0.186, 0.010, 0.010, 0.010, 4, 8)
	ms.brass.addSphere(0.14, 0.08, 0.186, 0.010, 0.010, 0.010, 4, 8)

	// Compact glass popping cabinet.
	ms.addGlassCabinet(0, 0.142, 0, 0.40, 0.40, 0.34, opts.Lit, false, rng)

	// Retro stepped marquee cap.
	ms.addScallopedRoof(0, 0.542, 0, 0.42, 0.36, 0.12, opts.Lit)

	// Optional tabletop popcorn boxes arranged beside the unit.
	if opts.Buckets > 0 {
		ms.addSideShelfBuckets(0.36, 0.0, 0, 0.16, 0.38, opts.Buckets, rng)
	}
}

func mpcrBuildCottonCandy(ms *mpcrMeshSet, opts mpcrOptions, rng *mpcrRNG) {
	wheelR := 0.30
	// Twin spoked bicycle wheels.
	ms.addSpokedWheel(-0.22, wheelR, 0.32, wheelR, 0.024, 14)
	ms.addSpokedWheel(-0.22, wheelR, -0.32, wheelR, 0.024, 14)
	ms.steel.addCylinder(-0.22, wheelR, -0.35, -0.22, wheelR, 0.35, 0.015, 0.015, 10, true, true)

	// Right support legs with rubber pads.
	for _, sz := range []float64{-0.24, 0.24} {
		ms.brass.addCylinder(0.30, 0.03, sz, 0.30, 0.36, sz, 0.016, 0.016, 10, true, true)
		ms.rubber.addCylinder(0.30, 0.0, sz, 0.30, 0.032, sz, 0.024, 0.020, 10, true, true)
	}

	// Lower enameled cabinet with pastel stripe panel.
	ms.enamel.addBox(0.04, 0.62, 0, 0.72, 0.54, 0.54)
	ms.stripeWhite.addBox(0.04, 0.62, 0.275, 0.56, 0.36, 0.010)
	ms.stripeWhite.addBox(0.04, 0.62, -0.275, 0.56, 0.36, 0.010)
	ms.brass.addBox(0.04, 0.90, 0, 0.76, 0.024, 0.58)

	// Push handle on right side.
	for _, sz := range []float64{-0.20, 0.20} {
		ms.brass.addCylinder(0.40, 0.86, sz, 0.60, 0.95, sz, 0.012, 0.012, 8, true, true)
	}
	ms.rubber.addCylinder(0.60, 0.95, -0.23, 0.60, 0.95, 0.23, 0.018, 0.018, 10, true, true)

	// Brushed stainless spinning pan & central sugar spinner head.
	panY := 0.91
	panR := 0.28
	ms.steel.addCylinder(0.02, panY, 0, 0.02, panY+0.16, 0, panR*0.86, panR, 24, true, false)
	ms.steel.addTorus(0.02, panY+0.16, 0, panR, 0.012, 24, 8, "y")
	ms.brass.addCylinder(0.02, panY+0.02, 0, 0.02, panY+0.13, 0, 0.065, 0.055, 16, true, true)
	// Fluffy spun-sugar cloud inside pan.
	ms.addPopcornMound(0.02, panY+0.10, 0, panR*0.72, 0.14, panR*0.72, 26, rng)

	// Crystal-clear hemispherical bubble shield dome.
	ms.glass.addHemisphere(0.02, panY+0.16, 0, panR*1.02, 0.34, panR*1.02, 10, 24, true)
	ms.brass.addTorus(0.02, panY+0.16, 0, panR*1.02, 0.010, 24, 6, "y")

	// Side cone-holder rack & spun-sugar paper cones.
	if opts.Buckets > 0 {
		ms.brass.addBox(0.48, 0.88, 0, 0.20, 0.018, 0.48)
		for i := 0; i < opts.Buckets; i++ {
			frac := 0.5
			if opts.Buckets > 1 {
				frac = float64(i) / float64(opts.Buckets-1)
			}
			pz := -0.18 + frac*0.36
			// Paper cone.
			ms.stripeWhite.addCylinder(0.48, 0.78, pz, 0.48, 1.02, pz, 0.008, 0.022, 10, true, true)
			// Spun-sugar puff cloud on top.
			puffR := rng.rangeF(0.065, 0.085)
			ms.popcorn.addSphere(0.48, 1.07, pz, puffR, puffR*1.15, puffR, 6, 10)
			ms.popcorn.addSphere(0.48+0.02, 1.12, pz-0.015, puffR*0.72, puffR*0.72, puffR*0.72, 5, 8)
		}
	}

	// Optional carnival pole lamp & backlit front badge.
	if opts.Lit {
		ms.brass.addCylinder(-0.30, 0.90, -0.22, -0.30, 1.48, -0.22, 0.014, 0.012, 8, true, true)
		ms.brass.addCylinder(-0.30, 1.48, -0.22, -0.14, 1.48, -0.22, 0.010, 0.010, 8, true, true)
		ms.lamp.addSphere(-0.14, 1.44, -0.22, 0.048, 0.056, 0.048, 6, 10)
		ms.lamp.addBox(0.04, 0.62, 0.283, 0.36, 0.16, 0.010)
	}
}

func mpcrBuildFairground(ms *mpcrMeshSet, opts mpcrOptions, rng *mpcrRNG) {
	// Four spoked circus wagon wheels (rear larger, front slightly smaller).
	rearR := 0.36
	frontR := 0.28
	ms.addSpokedWheel(-0.38, rearR, 0.42, rearR, 0.028, 16)
	ms.addSpokedWheel(-0.38, rearR, -0.42, rearR, 0.028, 16)
	ms.steel.addCylinder(-0.38, rearR, -0.45, -0.38, rearR, 0.45, 0.018, 0.018, 10, true, true)

	ms.addSpokedWheel(0.38, frontR, 0.40, frontR, 0.024, 12)
	ms.addSpokedWheel(0.38, frontR, -0.40, frontR, 0.024, 12)
	ms.steel.addCylinder(0.38, frontR, -0.43, 0.38, frontR, 0.43, 0.016, 0.016, 10, true, true)

	// Chassis bed & decorative Victorian wagon body.
	ms.enamel.addBox(0, 0.40, 0, 1.12, 0.06, 0.72)
	ms.enamel.addBox(0, 0.70, 0, 1.04, 0.56, 0.68)
	ms.brass.addBox(0, 0.99, 0, 1.08, 0.028, 0.72)
	// Decorative brass scrollwork rails on sides.
	for _, sz := range []float64{-0.346, 0.346} {
		ms.brass.addBox(0, 0.70, sz, 0.90, 0.42, 0.012)
		ms.enamel.addBox(0, 0.70, sz*1.015, 0.82, 0.34, 0.010)
	}

	// Front pull handle.
	for _, sz := range []float64{-0.22, 0.22} {
		ms.brass.addCylinder(0.52, 0.92, sz, 0.76, 1.02, sz, 0.013, 0.013, 8, true, true)
	}
	ms.rubber.addCylinder(0.76, 1.02, -0.25, 0.76, 1.02, 0.25, 0.020, 0.020, 10, true, true)

	// Glass popping showcase centered on wagon deck.
	ms.addGlassCabinet(-0.06, 1.00, 0, 0.78, 0.68, 0.58, opts.Lit, false, rng)

	// Side serving ledge with striped popcorn boxes.
	ms.brass.addBox(0.46, 1.00, 0, 0.22, 0.024, 0.62)
	ms.addSideShelfBuckets(0.47, 1.012, 0, 0.16, 0.50, opts.Buckets, rng)

	// Four tall brass canopy stanchions.
	canopyY := 1.88
	for _, sx := range []float64{-0.52, 0.52} {
		for _, sz := range []float64{-0.34, 0.34} {
			ms.brass.addCylinder(sx, 0.99, sz, sx, canopyY, sz, 0.018, 0.015, 10, true, true)
			ms.brass.addSphere(sx, canopyY+0.02, sz, 0.026, 0.026, 0.026, 5, 8)
		}
	}

	// Pitched red-and-white striped canvas canopy awning.
	stripes := 10
	canopyW := 1.48
	canopyD := 1.04
	peakH := 0.34
	stripW := canopyW / float64(stripes)
	slopeLen := math.Hypot(canopyD*0.5, peakH)
	slopeAng := math.Atan2(peakH, canopyD*0.5)
	for i := 0; i < stripes; i++ {
		sub := ms.stripeRed
		if i%2 == 1 {
			sub = ms.stripeWhite
		}
		px := -canopyW*0.5 + (float64(i)+0.5)*stripW
		// Front & rear pitched awning panels.
		sub.addRotatedBox(px, canopyY+peakH*0.5, canopyD*0.25, stripW*0.995, 0.024, slopeLen, slopeAng, 0, 0)
		sub.addRotatedBox(px, canopyY+peakH*0.5, -canopyD*0.25, stripW*0.995, 0.024, slopeLen, -slopeAng, 0, 0)
		// Hanging scalloped valance drops along eaves.
		sub.addBox(px, canopyY-0.06, canopyD*0.5, stripW*0.96, 0.12, 0.016)
		sub.addBox(px, canopyY-0.06, -canopyD*0.5, stripW*0.96, 0.12, 0.016)
		sub.addSphere(px, canopyY-0.12, canopyD*0.5, stripW*0.46, 0.032, 0.016, 4, 8)
		sub.addSphere(px, canopyY-0.12, -canopyD*0.5, stripW*0.46, 0.032, 0.016, 4, 8)
	}

	// Brass ridge pole & finials.
	ridgeY := canopyY + peakH + 0.015
	ms.brass.addCylinder(-canopyW*0.52, ridgeY, 0, canopyW*0.52, ridgeY, 0, 0.018, 0.018, 10, true, true)
	for _, sx := range []float64{-canopyW * 0.48, 0, canopyW * 0.48} {
		ms.brass.addCylinder(sx, ridgeY, 0, sx, ridgeY+0.14, 0, 0.016, 0.004, 8, true, true)
		ms.brass.addSphere(sx, ridgeY+0.07, 0, 0.022, 0.022, 0.022, 5, 8)
	}

	// Optional carnival marquee string bulbs under the canopy eaves.
	if opts.Lit {
		for i := 0; i < 6; i++ {
			bx := -0.55 + float64(i)*0.22
			ms.lamp.addSphere(bx, canopyY-0.03, canopyD*0.44, 0.022, 0.026, 0.022, 5, 8)
			ms.lamp.addSphere(bx, canopyY-0.03, -canopyD*0.44, 0.022, 0.026, 0.022, 5, 8)
		}
	}
}

func mpcrBuildBuckets(ms *mpcrMeshSet, opts mpcrOptions, rng *mpcrRNG) {
	// Concession serving tray on low rubber pads.
	for _, sx := range []float64{-0.32, 0.32} {
		for _, sz := range []float64{-0.18, 0.18} {
			ms.rubber.addCylinder(sx, 0.0, sz, sx, 0.012, sz, 0.020, 0.018, 8, true, true)
		}
	}
	trayY := 0.024
	ms.enamel.addBox(0, trayY, 0, 0.74, 0.022, 0.46)
	// Raised tray lip.
	ms.brass.addBox(0, trayY+0.018, 0.225, 0.74, 0.018, 0.014)
	ms.brass.addBox(0, trayY+0.018, -0.225, 0.74, 0.018, 0.014)
	ms.brass.addBox(-0.365, trayY+0.018, 0, 0.014, 0.018, 0.46)
	ms.brass.addBox(0.365, trayY+0.018, 0, 0.014, 0.018, 0.46)

	surfaceY := trayY + 0.011
	// Centerpiece jumbo cinema popcorn bucket.
	ms.addPopcornBucket(-0.04, surfaceY, 0.0, 0.075, 0.105, 0.24, 0.2, rng)

	// Additional striped popcorn boxes based on -buckets (0..5).
	offsets := [5][4]float64{
		{-0.22, -0.07, 0.046, 0.17},
		{0.15, -0.09, 0.044, 0.16},
		{-0.23, 0.11, 0.042, 0.15},
		{0.14, 0.11, 0.048, 0.18},
		{-0.05, -0.13, 0.038, 0.14},
	}
	for i := 0; i < opts.Buckets && i < len(offsets); i++ {
		o := offsets[i]
		ms.addPopcornBucket(o[0], surfaceY, o[1], o[2], o[2]*1.32, o[3], rng.rangeF(0, math.Pi), rng)
	}

	// Twin cinema fountain soda cups with domed lids and straws.
	cupPos := [2][2]float64{{0.28, -0.06}, {0.27, 0.10}}
	for idx, cp := range cupPos {
		cx, cz := cp[0], cp[1]
		ms.stripeRed.addCylinder(cx, surfaceY, cz, cx, surfaceY+0.17, cz, 0.032, 0.044, 14, true, true)
		ms.stripeWhite.addCylinder(cx, surfaceY+0.06, cz, cx, surfaceY+0.12, cz, 0.037, 0.041, 14, false, false)
		// Clear plastic dome lid.
		ms.glass.addHemisphere(cx, surfaceY+0.17, cz, 0.046, 0.028, 0.046, 5, 14, true)
		// Angled drinking straw.
		tilt := 0.025
		if idx == 1 {
			tilt = -0.022
		}
		ms.stripeWhite.addCylinder(cx, surfaceY+0.17, cz, cx+tilt, surfaceY+0.26, cz+0.015, 0.0045, 0.0045, 6, true, true)
	}

	// Stray popped kernels scattered on the tray.
	for i := 0; i < 16; i++ {
		kx := rng.rangeF(-0.30, 0.22)
		kz := rng.rangeF(-0.18, 0.18)
		kr := rng.rangeF(0.010, 0.016)
		ms.popcorn.addSphere(kx, surfaceY+kr*0.7, kz, kr*1.1, kr*0.85, kr, 4, 6)
	}

	// Optional backlit tabletop concession sign easel.
	if opts.Lit {
		ms.brass.addBox(-0.28, surfaceY+0.09, -0.15, 0.16, 0.18, 0.014)
		ms.lamp.addBox(-0.28, surfaceY+0.09, -0.141, 0.13, 0.14, 0.008)
	}
}

// ============================================================================
// Materials, scaling, grounding, and GLB export
// ============================================================================

func mpcrEnamelColor(name string) [3]float64 {
	switch name {
	case "black":
		return [3]float64{0.11, 0.12, 0.14}
	case "gold":
		return [3]float64{0.78, 0.59, 0.17}
	case "pink":
		return [3]float64{0.91, 0.48, 0.64}
	case "blue":
		return [3]float64{0.17, 0.48, 0.79}
	default: // red
		return [3]float64{0.72, 0.11, 0.14}
	}
}

func mpcrBuildScene(opts mpcrOptions) (*scenemodel.Built, mpcrReport, error) {
	ms := mpcrNewMeshSet()
	rng := mpcrNewRNG(opts.Seed)

	switch opts.Preset {
	case "cart":
		mpcrBuildCart(ms, opts, rng)
	case "cinema":
		mpcrBuildCinema(ms, opts, rng)
	case "tabletop":
		mpcrBuildTabletop(ms, opts, rng)
	case "cottoncandy":
		mpcrBuildCottonCandy(ms, opts, rng)
	case "fairground":
		mpcrBuildFairground(ms, opts, rng)
	case "buckets":
		mpcrBuildBuckets(ms, opts, rng)
	default:
		return nil, mpcrReport{}, fmt.Errorf("gen mesh popcorn: unknown style %q", opts.Preset)
	}

	// Apply uniform scale and ground cleanly onto Y = 0.
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for i := range sub.positions {
			sub.positions[i].X *= float32(opts.Scale)
			sub.positions[i].Y *= float32(opts.Scale)
			sub.positions[i].Z *= float32(opts.Scale)
			if float64(sub.positions[i].Y) < minY {
				minY = float64(sub.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) {
		shift := float32(-minY)
		for _, sub := range ms.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	enamelRGB := mpcrEnamelColor(opts.Color)
	enamelMat := scenemodel.Material{
		Name:      "enamel",
		BaseColor: math3d.Vec4{X: float32(enamelRGB[0]), Y: float32(enamelRGB[1]), Z: float32(enamelRGB[2]), W: 1},
		Roughness: 0.24,
		Metallic:  0.35,
	}
	brassMat := scenemodel.Material{
		Name:      "brass",
		BaseColor: math3d.Vec4{X: 0.83, Y: 0.65, Z: 0.24, W: 1},
		Roughness: 0.24,
		Metallic:  0.88,
	}
	glassMat := scenemodel.Material{
		Name:      "glass",
		BaseColor: math3d.Vec4{X: 0.85, Y: 0.94, Z: 0.98, W: 0.28},
		Roughness: 0.06,
		Metallic:  0.05,
		AlphaMode: render3d.AlphaBlend,
	}
	steelMat := scenemodel.Material{
		Name:        "steel",
		DoubleSided: true,
		BaseColor:   math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.84, W: 1},
		Roughness:   0.22,
		Metallic:    0.86,
	}

	popcornRGB := [3]float64{0.96, 0.88, 0.62}
	if opts.Preset == "cottoncandy" {
		if opts.Color == "blue" {
			popcornRGB = [3]float64{0.68, 0.88, 0.98}
		} else {
			popcornRGB = [3]float64{0.98, 0.72, 0.84}
		}
	}
	popcornMat := scenemodel.Material{
		Name:      "popcorn",
		BaseColor: math3d.Vec4{X: float32(popcornRGB[0]), Y: float32(popcornRGB[1]), Z: float32(popcornRGB[2]), W: 1},
		Roughness: 0.82,
		Metallic:  0.0,
	}
	rubberMat := scenemodel.Material{
		Name:      "rubber",
		BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.13, W: 1},
		Roughness: 0.88,
		Metallic:  0.0,
	}
	stripeRedMat := scenemodel.Material{
		Name:      "stripe_red",
		BaseColor: math3d.Vec4{X: 0.78, Y: 0.13, Z: 0.16, W: 1},
		Roughness: 0.55,
		Metallic:  0.0,
	}
	stripeWhiteMat := scenemodel.Material{
		Name:      "stripe_white",
		BaseColor: math3d.Vec4{X: 0.96, Y: 0.94, Z: 0.90, W: 1},
		Roughness: 0.58,
		Metallic:  0.0,
	}

	lampMat := scenemodel.Material{
		Name:      "lamp",
		BaseColor: math3d.Vec4{X: 0.85, Y: 0.80, Z: 0.69, W: 1},
		Roughness: 0.35,
		Metallic:  0.0,
	}
	if opts.Lit {
		lampMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.86, Z: 0.52, W: 1}
		lampMat.Roughness = 0.15
		lampMat.Emissive = math3d.Vec3{X: 1.8, Y: 1.35, Z: 0.55}
	}

	type mpcrSpec struct {
		sub *mpcrSubmesh
		mat scenemodel.Material
	}
	specs := []mpcrSpec{
		{ms.enamel, enamelMat},
		{ms.brass, brassMat},
		{ms.glass, glassMat},
		{ms.steel, steelMat},
		{ms.popcorn, popcornMat},
		{ms.rubber, rubberMat},
		{ms.stripeRed, stripeRedMat},
		{ms.stripeWhite, stripeWhiteMat},
		{ms.lamp, lampMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("popcorn")
	if err := root.AddChild(node); err != nil {
		return nil, mpcrReport{}, fmt.Errorf("gen mesh popcorn: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"popcorn": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "popcorn",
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

	rep := mpcrReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Lit:       opts.Lit,
		Buckets:   opts.Buckets,
		Color:     opts.Color,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mpcrCleanVec3(bMin),
		BoundsMax: mpcrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpcrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mpcrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpopcorn-*.tmp")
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

func mpcrWriteGLB(outPath string, opts mpcrOptions) (mpcrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mpcrReport{}, errors.New("gen mesh popcorn: output path is required")
	}

	built, rep, err := mpcrBuildScene(opts)
	if err != nil {
		return mpcrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpcrReport{}, fmt.Errorf("gen mesh popcorn: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpcrReport{}, fmt.Errorf("gen mesh popcorn: mkdir: %w", err)
	}
	if err := mpcrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpcrReport{}, fmt.Errorf("gen mesh popcorn: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
