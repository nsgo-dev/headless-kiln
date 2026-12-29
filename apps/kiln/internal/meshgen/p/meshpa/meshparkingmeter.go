package meshpa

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
	mpkmDefaultPreset  = "classic"
	mpkmDefaultScale   = 1.0
	mpkmDefaultExpired = true
	mpkmDefaultSolar   = false
	mpkmDefaultColor   = "silver"
	mpkmDefaultSeed    = int64(1)
)

const (
	mpkmMatHousing   = 0
	mpkmMatPost      = 1
	mpkmMatGlass     = 2
	mpkmMatIndicator = 3
	mpkmMatChrome    = 4
	mpkmMatSolar     = 5
	mpkmMatGlow      = 6
	mpkmMatCount     = 7
)

var MeshparkingmeterCommand = &clikit.Command{
	Name:    "meshparkingmeter",
	Summary: "Generate procedural sidewalk parking meter, dual-head meter, pay kiosk, EV charger, and barrier gate GLBs (classic, double, kiosk, ev, barrier, retro)",
	Define:  mpkmDefine,
}

type mpkmOptions struct {
	Preset  string
	Scale   float64
	Expired bool
	Solar   bool
	Color   string
	Seed    int64
}

type mpkmReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Expired   bool       `json:"expired"`
	Solar     bool       `json:"solar"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mpkmResult struct {
	clikit.Result
	mpkmReport
}

func mpkmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		expired bool
		solar   bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mpkmDefaultPreset, "parking meter `style`: classic, double, kiosk, ev, barrier, or retro; kiln gen mesh fuelpump -style ev makes a fast charger and kiln gen mesh roadbarrier -style boomgate a boom gate that opens")
	fs.Float64Var(&scale, "scale", mpkmDefaultScale, "uniform prop `scale` multiplier (> 0)")
	fs.BoolVar(&expired, "expired", mpkmDefaultExpired, "show red expired flag/warning instead of green active indicator")
	fs.BoolVar(&solar, "solar", mpkmDefaultSolar, "include top angled solar cell panel")
	fs.StringVar(&color, "color", mpkmDefaultColor, "housing finish `color`: silver, gray, yellow, blue, or rusted")
	fs.Int64Var(&seed, "seed", mpkmDefaultSeed, "deterministic PRNG `seed` for subtle hardware and finish variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh parkingmeter takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh parkingmeter needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mpkmValidPreset(preset) {
			return clikit.Usagef("-style must be classic, double, kiosk, ev, barrier, or retro, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if !mpkmValidColor(color) {
			return clikit.Usagef("-color must be silver, gray, yellow, blue, or rusted, got %q", color)
		}

		opts := mpkmOptions{
			Preset:  preset,
			Scale:   scale,
			Expired: expired,
			Solar:   solar,
			Color:   color,
			Seed:    seed,
		}

		rep, err := mpkmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpkmResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshparkingmeter"},
			mpkmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, scale=%.2f, expired=%t, solar=%t, color=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Scale, rep.Expired, rep.Solar, rep.Color, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mpkmValidPreset(preset string) bool {
	switch preset {
	case "classic", "double", "kiosk", "ev", "barrier", "retro":
		return true
	default:
		return false
	}
}

func mpkmValidColor(color string) bool {
	switch color {
	case "silver", "gray", "yellow", "blue", "rusted":
		return true
	default:
		return false
	}
}

type mpkmRNG struct {
	state uint64
}

func mpkmNewRNG(seed int64) *mpkmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpkmRNG{state: s}
}

func (r *mpkmRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mpkmRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mpkmRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mpkmVec3 struct {
	x, y, z float64
}

func mpkmV3(x, y, z float64) mpkmVec3           { return mpkmVec3{x, y, z} }
func mpkmAdd(a, b mpkmVec3) mpkmVec3            { return mpkmVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mpkmSub(a, b mpkmVec3) mpkmVec3            { return mpkmVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mpkmScale3(a mpkmVec3, s float64) mpkmVec3 { return mpkmVec3{a.x * s, a.y * s, a.z * s} }
func mpkmDot(a, b mpkmVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func mpkmCross(a, b mpkmVec3) mpkmVec3 {
	return mpkmVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mpkmLen(v mpkmVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mpkmNormalize(v mpkmVec3) mpkmVec3 {
	l := mpkmLen(v)
	if l < 1e-12 {
		return mpkmVec3{0, 1, 0}
	}
	return mpkmVec3{v.x / l, v.y / l, v.z / l}
}

func mpkmRotX(v mpkmVec3, angle float64) mpkmVec3 {
	c, s := math.Cos(angle), math.Sin(angle)
	return mpkmVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mpkmRotY(v mpkmVec3, angle float64) mpkmVec3 {
	c, s := math.Cos(angle), math.Sin(angle)
	return mpkmVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mpkmRotZ(v mpkmVec3, angle float64) mpkmVec3 {
	c, s := math.Cos(angle), math.Sin(angle)
	return mpkmVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

type mpkmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mpkmSubmesh) addVertex(p, n mpkmVec3, u, v float64) uint32 {
	nn := mpkmNormalize(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpkmSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mpkmSubmesh) addFlatQuad(p0, p1, p2, p3 mpkmVec3, uScale, vScale float64) {
	n := mpkmNormalize(mpkmCross(mpkmSub(p1, p0), mpkmSub(p2, p0)))
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, uScale, 0)
	i2 := m.addVertex(p2, n, uScale, vScale)
	i3 := m.addVertex(p3, n, 0, vScale)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

// mpkmAddBox adds an axis-aligned box centered at center with full extents (sx, sy, sz).
func mpkmAddBox(m *mpkmSubmesh, center mpkmVec3, sx, sy, sz float64) {
	mpkmAddRotBox(m, center, sx, sy, sz, 0, 0, 0)
}

// mpkmAddRotBox adds a box centered at center, rotated by Euler angles (rx, ry, rz) in radians.
func mpkmAddRotBox(m *mpkmSubmesh, center mpkmVec3, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xform := func(x, y, z float64) mpkmVec3 {
		v := mpkmV3(x, y, z)
		if rx != 0 {
			v = mpkmRotX(v, rx)
		}
		if ry != 0 {
			v = mpkmRotY(v, ry)
		}
		if rz != 0 {
			v = mpkmRotZ(v, rz)
		}
		return mpkmAdd(center, v)
	}

	// +Z front
	m.addFlatQuad(xform(-hx, -hy, hz), xform(hx, -hy, hz), xform(hx, hy, hz), xform(-hx, hy, hz), sx, sy)
	// -Z back
	m.addFlatQuad(xform(hx, -hy, -hz), xform(-hx, -hy, -hz), xform(-hx, hy, -hz), xform(hx, hy, -hz), sx, sy)
	// +X right
	m.addFlatQuad(xform(hx, -hy, hz), xform(hx, -hy, -hz), xform(hx, hy, -hz), xform(hx, hy, hz), sz, sy)
	// -X left
	m.addFlatQuad(xform(-hx, -hy, -hz), xform(-hx, -hy, hz), xform(-hx, hy, hz), xform(-hx, hy, -hz), sz, sy)
	// +Y top
	m.addFlatQuad(xform(-hx, hy, hz), xform(hx, hy, hz), xform(hx, hy, -hz), xform(-hx, hy, -hz), sx, sz)
	// -Y bottom
	m.addFlatQuad(xform(-hx, -hy, -hz), xform(hx, -hy, -hz), xform(hx, -hy, hz), xform(-hx, -hy, hz), sx, sz)
}

// mpkmAddFrustum adds a vertical cylinder or frustum from y0 to y1 centered on (cx, cz).
func mpkmAddFrustum(m *mpkmSubmesh, cx, cz, y0, y1, r0, r1 float64, segs int, capBottom, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	h := y1 - y0
	slope := (r0 - r1) / math.Max(math.Abs(h), 1e-6)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mpkmNormalize(mpkmV3(ca, slope, sa))
		ring0[i] = m.addVertex(mpkmV3(cx+r0*ca, y0, cz+r0*sa), n, u, 0)
		ring1[i] = m.addVertex(mpkmV3(cx+r1*ca, y1, cz+r1*sa), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring1[i], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring0[i+1])
	}

	if capTop && r1 > 1e-6 {
		nTop := mpkmV3(0, 1, 0)
		cIdx := m.addVertex(mpkmV3(cx, y1, cz), nTop, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = m.addVertex(mpkmV3(cx+r1*ca, y1, cz+r1*sa), nTop, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, rim[(i+1)%segs], rim[i])
		}
	}

	if capBottom && r0 > 1e-6 {
		nBot := mpkmV3(0, -1, 0)
		cIdx := m.addVertex(mpkmV3(cx, y0, cz), nBot, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = m.addVertex(mpkmV3(cx+r0*ca, y0, cz+r0*sa), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, rim[i], rim[(i+1)%segs])
		}
	}
}

// mpkmAddCylinderBetween connects points p0 and p1 with a cylinder of radius r0..r1.
func mpkmAddCylinderBetween(m *mpkmSubmesh, p0, p1 mpkmVec3, r0, r1 float64, segs int, capEnds bool) {
	axis := mpkmSub(p1, p0)
	length := mpkmLen(axis)
	if length < 1e-6 {
		return
	}
	dir := mpkmScale3(axis, 1.0/length)
	ref := mpkmV3(0, 1, 0)
	if math.Abs(mpkmDot(dir, ref)) > 0.95 {
		ref = mpkmV3(1, 0, 0)
	}
	uAxis := mpkmNormalize(mpkmCross(ref, dir))
	vAxis := mpkmCross(dir, uAxis)

	if segs < 3 {
		segs = 3
	}
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mpkmAdd(mpkmScale3(uAxis, ca), mpkmScale3(vAxis, sa))
		ring0[i] = m.addVertex(mpkmAdd(p0, mpkmScale3(radial, r0)), radial, u, 0)
		ring1[i] = m.addVertex(mpkmAdd(p1, mpkmScale3(radial, r1)), radial, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if capEnds {
		if r0 > 1e-6 {
			n0 := mpkmScale3(dir, -1)
			c0 := m.addVertex(p0, n0, 0.5, 0.5)
			rim := make([]uint32, segs)
			for i := 0; i < segs; i++ {
				ang := float64(i) * 2 * math.Pi / float64(segs)
				radial := mpkmAdd(mpkmScale3(uAxis, math.Cos(ang)), mpkmScale3(vAxis, math.Sin(ang)))
				rim[i] = m.addVertex(mpkmAdd(p0, mpkmScale3(radial, r0)), n0, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
			}
			for i := 0; i < segs; i++ {
				m.addTri(c0, rim[(i+1)%segs], rim[i])
			}
		}
		if r1 > 1e-6 {
			c1 := m.addVertex(p1, dir, 0.5, 0.5)
			rim := make([]uint32, segs)
			for i := 0; i < segs; i++ {
				ang := float64(i) * 2 * math.Pi / float64(segs)
				radial := mpkmAdd(mpkmScale3(uAxis, math.Cos(ang)), mpkmScale3(vAxis, math.Sin(ang)))
				rim[i] = m.addVertex(mpkmAdd(p1, mpkmScale3(radial, r1)), dir, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
			}
			for i := 0; i < segs; i++ {
				m.addTri(c1, rim[i], rim[(i+1)%segs])
			}
		}
	}
}

// mpkmAddEllipsoid adds a full or upper-hemisphere ellipsoid centered at center.
func mpkmAddEllipsoid(m *mpkmSubmesh, center mpkmVec3, rx, ry, rz float64, stacks, slices int, upperOnly bool) {
	if stacks < 2 {
		stacks = 2
	}
	if slices < 6 {
		slices = 6
	}
	phiStart := -math.Pi * 0.5
	if upperOnly {
		phiStart = 0
	}
	phiEnd := math.Pi * 0.5

	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := phiStart + (phiEnd-phiStart)*v
		cp, sp := math.Cos(phi), math.Sin(phi)
		row := make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			p := mpkmV3(center.x+rx*cp*ct, center.y+ry*sp, center.z+rz*cp*st)
			n := mpkmNormalize(mpkmV3(cp*ct/math.Max(rx, 1e-5), sp/math.Max(ry, 1e-5), cp*st/math.Max(rz, 1e-5)))
			row[j] = m.addVertex(p, n, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

// mpkmAddTorus adds a torus oriented around the given axis ("x", "y", or "z").
func mpkmAddTorus(m *mpkmSubmesh, center mpkmVec3, majorR, minorR float64, majorSegs, minorSegs int, axis string) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)

			r := majorR + minorR*cp
			// Default torus in XZ plane around Y axis.
			lx, ly, lz := r*ct, minorR*sp, r*st
			nx, ny, nz := cp*ct, sp, cp*st

			var p, n mpkmVec3
			switch axis {
			case "z":
				p = mpkmV3(lx, lz, ly)
				n = mpkmV3(nx, nz, ny)
			case "x":
				p = mpkmV3(ly, lx, lz)
				n = mpkmV3(ny, nx, nz)
			default:
				p = mpkmV3(lx, ly, lz)
				n = mpkmV3(nx, ny, nz)
			}
			row[j] = m.addVertex(mpkmAdd(center, p), n, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

// mpkmAddTubePath sweeps a circular tube along a 3D polyline.
func mpkmAddTubePath(m *mpkmSubmesh, pts []mpkmVec3, radius float64, radialSegs int) {
	if len(pts) < 2 {
		return
	}
	if radialSegs < 4 {
		radialSegs = 4
	}
	rings := make([][]uint32, len(pts))
	prevU := mpkmV3(1, 0, 0)

	for i, p := range pts {
		var tangent mpkmVec3
		switch {
		case i == 0:
			tangent = mpkmNormalize(mpkmSub(pts[1], pts[0]))
		case i == len(pts)-1:
			tangent = mpkmNormalize(mpkmSub(pts[i], pts[i-1]))
		default:
			tangent = mpkmNormalize(mpkmSub(pts[i+1], pts[i-1]))
		}
		// Parallel-transport frame to avoid twists.
		uAxis := mpkmSub(prevU, mpkmScale3(tangent, mpkmDot(prevU, tangent)))
		if mpkmLen(uAxis) < 1e-4 {
			ref := mpkmV3(0, 0, 1)
			if math.Abs(mpkmDot(tangent, ref)) > 0.9 {
				ref = mpkmV3(1, 0, 0)
			}
			uAxis = mpkmCross(ref, tangent)
		}
		uAxis = mpkmNormalize(uAxis)
		vAxis := mpkmCross(tangent, uAxis)
		prevU = uAxis

		vCoord := float64(i) / float64(len(pts)-1)
		ring := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			uCoord := float64(j) / float64(radialSegs)
			ang := uCoord * 2 * math.Pi
			radial := mpkmAdd(mpkmScale3(uAxis, math.Cos(ang)), mpkmScale3(vAxis, math.Sin(ang)))
			ring[j] = m.addVertex(mpkmAdd(p, mpkmScale3(radial, radius)), radial, uCoord, vCoord)
		}
		rings[i] = ring
	}
	for i := 0; i < len(pts)-1; i++ {
		for j := 0; j < radialSegs; j++ {
			a := rings[i][j]
			b := rings[i][j+1]
			c := rings[i+1][j+1]
			d := rings[i+1][j]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

// mpkmAddArchExtrusion extrudes a semicircular-arch profile along Z centered at center.
func mpkmAddArchExtrusion(m *mpkmSubmesh, center mpkmVec3, width, straightH, archR, depth float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	hw := width * 0.5
	hz := depth * 0.5

	// Profile points in XY (local to center, y=0 at base of straight section).
	profile := make([][2]float64, 0, segs+3)
	profile = append(profile, [2]float64{-hw, 0})
	profile = append(profile, [2]float64{hw, 0})
	for i := 0; i <= segs; i++ {
		ang := float64(i) * math.Pi / float64(segs)
		profile = append(profile, [2]float64{hw * math.Cos(ang), straightH + archR*math.Sin(ang)})
	}

	nPts := len(profile)
	// Side perimeter strip.
	for i := 0; i < nPts; i++ {
		j := (i + 1) % nPts
		p0 := mpkmV3(center.x+profile[i][0], center.y+profile[i][1], center.z-hz)
		p1 := mpkmV3(center.x+profile[j][0], center.y+profile[j][1], center.z-hz)
		p2 := mpkmV3(center.x+profile[j][0], center.y+profile[j][1], center.z+hz)
		p3 := mpkmV3(center.x+profile[i][0], center.y+profile[i][1], center.z+hz)
		m.addFlatQuad(p0, p1, p2, p3, 0.2, depth)
	}

	// Front (+Z) and back (-Z) caps using centroid fan.
	cy := straightH * 0.55
	fCenter := m.addVertex(mpkmV3(center.x, center.y+cy, center.z+hz), mpkmV3(0, 0, 1), 0.5, 0.5)
	bCenter := m.addVertex(mpkmV3(center.x, center.y+cy, center.z-hz), mpkmV3(0, 0, -1), 0.5, 0.5)
	fRim := make([]uint32, nPts)
	bRim := make([]uint32, nPts)
	for i, pt := range profile {
		u := 0.5 + pt[0]/math.Max(width, 1e-4)
		v := pt[1] / math.Max(straightH+archR, 1e-4)
		fRim[i] = m.addVertex(mpkmV3(center.x+pt[0], center.y+pt[1], center.z+hz), mpkmV3(0, 0, 1), u, v)
		bRim[i] = m.addVertex(mpkmV3(center.x+pt[0], center.y+pt[1], center.z-hz), mpkmV3(0, 0, -1), u, v)
	}
	for i := 0; i < nPts; i++ {
		j := (i + 1) % nPts
		m.addTri(fCenter, fRim[i], fRim[j])
		m.addTri(bCenter, bRim[j], bRim[i])
	}
}

type mpkmBuilder struct {
	opts mpkmOptions
	rng  *mpkmRNG
	mats [mpkmMatCount]mpkmSubmesh
}

func mpkmNewBuilder(opts mpkmOptions) *mpkmBuilder {
	return &mpkmBuilder{
		opts: opts,
		rng:  mpkmNewRNG(opts.Seed),
	}
}

// addCurbPost builds a grounded sidewalk mounting flange with bolts and vertical steel post.
func (b *mpkmBuilder) addCurbPost(postH, postR, baseR float64) {
	post := &b.mats[mpkmMatPost]
	chrome := &b.mats[mpkmMatChrome]

	// Grounded mounting flange plate + tapered collar.
	mpkmAddFrustum(post, 0, 0, 0.0, 0.024, baseR, baseR*0.96, 16, true, true)
	mpkmAddFrustum(post, 0, 0, 0.024, 0.065, baseR*0.72, postR*1.28, 16, false, true)

	// 4 anchor hex bolts around base flange.
	boltAngOffset := b.rng.rangeFloat(0, math.Pi*0.25)
	for i := 0; i < 4; i++ {
		ang := boltAngOffset + float64(i)*math.Pi*0.5
		bx := (baseR * 0.78) * math.Cos(ang)
		bz := (baseR * 0.78) * math.Sin(ang)
		mpkmAddFrustum(chrome, bx, bz, 0.022, 0.042, 0.009, 0.009, 6, false, true)
	}

	// Main galvanized steel post.
	mpkmAddFrustum(post, 0, 0, 0.060, postH, postR, postR, 18, false, true)
}

// addSolarPanel adds an angled photovoltaic panel on a short steel mounting stem.
func (b *mpkmBuilder) addSolarPanel(anchor mpkmVec3, width, depth, tiltRad float64) {
	post := &b.mats[mpkmMatPost]
	chrome := &b.mats[mpkmMatChrome]
	solar := &b.mats[mpkmMatSolar]

	stemH := 0.09
	mpkmAddFrustum(post, anchor.x, anchor.z, anchor.y, anchor.y+stemH, 0.015, 0.013, 12, true, true)

	panelCenter := mpkmV3(anchor.x, anchor.y+stemH+0.015, anchor.z)
	// Aluminum perimeter frame backing.
	mpkmAddRotBox(chrome, panelCenter, width+0.022, 0.018, depth+0.022, tiltRad, 0, 0)
	// Dark solar photovoltaic cell surface slightly proud of the frame.
	off := mpkmRotX(mpkmV3(0, 0.008, 0), tiltRad)
	mpkmAddRotBox(solar, mpkmAdd(panelCenter, off), width, 0.008, depth, tiltRad, 0, 0)
}

// addClassicHead builds one iconic dome-top coin parking meter head mounted at basePos.
func (b *mpkmBuilder) addClassicHead(basePos mpkmVec3) float64 {
	housing := &b.mats[mpkmMatHousing]
	post := &b.mats[mpkmMatPost]
	glass := &b.mats[mpkmMatGlass]
	ind := &b.mats[mpkmMatIndicator]
	chrome := &b.mats[mpkmMatChrome]

	// Neck clamp collar with tightening bolts.
	mpkmAddFrustum(post, basePos.x, basePos.z, basePos.y, basePos.y+0.055, 0.042, 0.046, 16, true, true)
	mpkmAddBox(chrome, mpkmV3(basePos.x, basePos.y+0.028, basePos.z), 0.098, 0.016, 0.016)

	// Lower coin vault housing (cast aluminum body).
	vaultY0 := basePos.y + 0.055
	vaultH := 0.175
	mpkmAddBox(housing, mpkmV3(basePos.x, vaultY0+vaultH*0.5, basePos.z), 0.135, vaultH, 0.112)
	// Side reinforcement ribs on vault.
	mpkmAddBox(housing, mpkmV3(basePos.x-0.070, vaultY0+vaultH*0.5, basePos.z), 0.010, vaultH*0.85, 0.072)
	mpkmAddBox(housing, mpkmV3(basePos.x+0.070, vaultY0+vaultH*0.5, basePos.z), 0.010, vaultH*0.85, 0.072)

	// Front recessed coin vault door + chrome keyhole lock.
	mpkmAddBox(post, mpkmV3(basePos.x, vaultY0+vaultH*0.48, basePos.z+0.058), 0.096, 0.120, 0.010)
	mpkmAddCylinderBetween(chrome,
		mpkmV3(basePos.x+0.024, vaultY0+vaultH*0.52, basePos.z+0.060),
		mpkmV3(basePos.x+0.024, vaultY0+vaultH*0.52, basePos.z+0.072),
		0.011, 0.010, 12, true)

	// Mid belt trim between vault and upper head.
	midY := vaultY0 + vaultH
	mpkmAddBox(housing, mpkmV3(basePos.x, midY+0.014, basePos.z), 0.152, 0.028, 0.126)

	// Upper arched dome housing.
	headBaseY := midY + 0.028
	mpkmAddArchExtrusion(housing, mpkmV3(basePos.x, headBaseY, basePos.z), 0.156, 0.085, 0.078, 0.118, 16)

	// Front and back window bezels (chrome frame strips).
	for _, zSign := range []float64{1.0, -1.0} {
		// Recessed dial backing plate visible through glass.
		mpkmAddBox(post, mpkmV3(basePos.x, headBaseY+0.082, basePos.z+zSign*0.056), 0.106, 0.096, 0.008)
		// Clear curved glass dome window on front & back.
		mpkmAddEllipsoid(glass, mpkmV3(basePos.x, headBaseY+0.085, basePos.z+zSign*0.058), 0.056, 0.058, 0.018, 8, 14, false)
	}

	// Interior indicator flag: prominent red EXPIRED flag or green active dial bar.
	flagTilt := b.rng.rangeFloat(-0.06, 0.06)
	if b.opts.Expired {
		// Raised red EXPIRED warning flag filling upper window.
		mpkmAddRotBox(ind, mpkmV3(basePos.x, headBaseY+0.098, basePos.z+0.061), 0.078, 0.044, 0.007, 0, 0, flagTilt)
		mpkmAddRotBox(ind, mpkmV3(basePos.x, headBaseY+0.098, basePos.z-0.061), 0.078, 0.044, 0.007, 0, 0, -flagTilt)
	} else {
		// Tilted green active time-remaining needle/flag.
		mpkmAddRotBox(ind, mpkmV3(basePos.x+0.012, headBaseY+0.078, basePos.z+0.061), 0.058, 0.022, 0.007, 0, 0, 0.42+flagTilt)
		mpkmAddRotBox(ind, mpkmV3(basePos.x-0.012, headBaseY+0.078, basePos.z-0.061), 0.058, 0.022, 0.007, 0, 0, -0.42-flagTilt)
	}

	// Chrome coin slot bezel on right side of upper head + instruction plate on front.
	mpkmAddBox(chrome, mpkmV3(basePos.x+0.081, headBaseY+0.052, basePos.z+0.012), 0.014, 0.044, 0.032)
	mpkmAddBox(post, mpkmV3(basePos.x+0.088, headBaseY+0.052, basePos.z+0.012), 0.004, 0.026, 0.006)
	mpkmAddBox(chrome, mpkmV3(basePos.x, headBaseY+0.016, basePos.z+0.062), 0.082, 0.024, 0.006)

	return headBaseY + 0.085 + 0.078
}

func (b *mpkmBuilder) buildClassic() {
	postH := 0.92
	b.addCurbPost(postH, 0.032, 0.088)
	topY := b.addClassicHead(mpkmV3(0, postH, 0))
	if b.opts.Solar {
		b.addSolarPanel(mpkmV3(0, topY-0.008, 0), 0.16, 0.13, -0.42)
	}
}

func (b *mpkmBuilder) buildDouble() {
	post := &b.mats[mpkmMatPost]
	housing := &b.mats[mpkmMatHousing]

	postH := 0.80
	b.addCurbPost(postH, 0.036, 0.102)

	// Central Y-bracket hub.
	mpkmAddFrustum(housing, 0, 0, postH-0.01, postH+0.075, 0.048, 0.052, 16, true, true)

	// Twin Y-bracket arms branching left (-X) and right (+X).
	armSpan := 0.185
	armTopY := postH + 0.145
	for _, xSign := range []float64{-1.0, 1.0} {
		pStart := mpkmV3(xSign*0.022, postH+0.035, 0)
		pEnd := mpkmV3(xSign*armSpan, armTopY, 0)
		mpkmAddCylinderBetween(housing, pStart, pEnd, 0.028, 0.026, 12, true)
		// Gusset strut underneath arm.
		mpkmAddCylinderBetween(post, mpkmV3(xSign*0.028, postH+0.010, 0), mpkmV3(xSign*armSpan*0.65, postH+0.095, 0), 0.014, 0.012, 8, true)
		// Vertical mounting socket for meter head.
		mpkmAddFrustum(housing, xSign*armSpan, 0, armTopY-0.02, armTopY+0.035, 0.034, 0.034, 14, true, true)
	}

	topLeft := b.addClassicHead(mpkmV3(-armSpan, armTopY+0.03, 0))
	topRight := b.addClassicHead(mpkmV3(armSpan, armTopY+0.03, 0))
	topY := math.Max(topLeft, topRight)

	if b.opts.Solar {
		// Central riser stem between the two heads supporting a shared solar panel.
		mpkmAddFrustum(post, 0, 0, postH+0.07, topY+0.02, 0.016, 0.014, 10, false, true)
		b.addSolarPanel(mpkmV3(0, topY+0.015, 0), 0.28, 0.16, -0.40)
	}
}

func (b *mpkmBuilder) buildKiosk() {
	housing := &b.mats[mpkmMatHousing]
	post := &b.mats[mpkmMatPost]
	glass := &b.mats[mpkmMatGlass]
	ind := &b.mats[mpkmMatIndicator]
	chrome := &b.mats[mpkmMatChrome]
	glow := &b.mats[mpkmMatGlow]

	// Grounded steel anchor plinth with 4 corner bolts.
	mpkmAddBox(post, mpkmV3(0, 0.035, 0), 0.50, 0.070, 0.42)
	for _, sx := range []float64{-0.21, 0.21} {
		for _, sz := range []float64{-0.17, 0.17} {
			mpkmAddFrustum(chrome, sx, sz, 0.068, 0.088, 0.011, 0.011, 6, false, true)
		}
	}

	// Main tall pay-and-display cabinet.
	cabY0 := 0.070
	cabH := 1.56
	cabW := 0.42
	cabD := 0.34
	mpkmAddBox(housing, mpkmV3(0, cabY0+cabH*0.5, 0), cabW, cabH, cabD)

	// Side accent trim rails.
	mpkmAddBox(post, mpkmV3(-cabW*0.5-0.008, cabY0+cabH*0.5, 0), 0.016, cabH*0.96, cabD*0.86)
	mpkmAddBox(post, mpkmV3(cabW*0.5+0.008, cabY0+cabH*0.5, 0), 0.016, cabH*0.96, cabD*0.86)

	// Top angled rain hood / visor overhanging front fascia.
	mpkmAddRotBox(housing, mpkmV3(0, cabY0+cabH+0.025, 0.045), cabW+0.04, 0.045, cabD+0.12, 0.10, 0, 0)

	// Recessed front control fascia panel.
	frontZ := cabD * 0.5
	mpkmAddBox(post, mpkmV3(0, 1.12, frontZ+0.006), 0.34, 0.72, 0.016)

	// Backlit LCD screen + glass protective cover.
	mpkmAddBox(glow, mpkmV3(0, 1.32, frontZ+0.014), 0.22, 0.14, 0.008)
	mpkmAddBox(glass, mpkmV3(0, 1.32, frontZ+0.020), 0.23, 0.15, 0.006)

	// Status LED header bar above LCD (red when expired/out-of-order, green when active).
	mpkmAddBox(ind, mpkmV3(0, 1.43, frontZ+0.016), 0.26, 0.024, 0.010)

	// 3x4 tactile metallic keypad grid.
	for row := 0; row < 4; row++ {
		for col := 0; col < 3; col++ {
			kx := -0.065 + float64(col)*0.036
			ky := 1.18 - float64(row)*0.030
			mpkmAddBox(chrome, mpkmV3(kx, ky, frontZ+0.018), 0.024, 0.018, 0.010)
		}
	}

	// Card reader & coin slot bezels on right of keypad.
	mpkmAddBox(chrome, mpkmV3(0.095, 1.17, frontZ+0.018), 0.068, 0.042, 0.014)
	mpkmAddBox(chrome, mpkmV3(0.095, 1.10, frontZ+0.018), 0.042, 0.052, 0.014)

	// Recessed receipt/ticket dispenser chute at waist height.
	mpkmAddBox(chrome, mpkmV3(0, 0.86, frontZ+0.016), 0.16, 0.075, 0.018)
	mpkmAddBox(post, mpkmV3(0, 0.86, frontZ+0.024), 0.12, 0.042, 0.008)

	// Lower service vault door panel.
	mpkmAddBox(post, mpkmV3(0, 0.42, frontZ+0.006), 0.32, 0.56, 0.012)
	mpkmAddCylinderBetween(chrome, mpkmV3(0.11, 0.56, frontZ+0.010), mpkmV3(0.11, 0.56, frontZ+0.024), 0.012, 0.011, 12, true)

	// Kiosk always includes its rooftop solar panel; -solar adds an enlarged dual-module array.
	panelW := 0.44
	panelD := 0.36
	if b.opts.Solar {
		panelW = 0.58
		panelD = 0.44
	}
	b.addSolarPanel(mpkmV3(0, cabY0+cabH+0.045, -0.02), panelW, panelD, -0.45)
}

func (b *mpkmBuilder) buildEV() {
	housing := &b.mats[mpkmMatHousing]
	post := &b.mats[mpkmMatPost]
	glass := &b.mats[mpkmMatGlass]
	ind := &b.mats[mpkmMatIndicator]
	chrome := &b.mats[mpkmMatChrome]
	glow := &b.mats[mpkmMatGlow]

	// Grounded chamfered concrete/steel pedestal plinth.
	mpkmAddBox(post, mpkmV3(0, 0.045, 0), 0.46, 0.090, 0.36)
	mpkmAddBox(chrome, mpkmV3(0, 0.096, 0), 0.38, 0.016, 0.28)

	// Sleek modern EV charger pedestal column.
	colY0 := 0.104
	colH := 1.44
	mpkmAddBox(housing, mpkmV3(0, colY0+colH*0.5, 0), 0.32, colH, 0.22)
	// Rounded side edge columns for sleek modern silhouette.
	mpkmAddFrustum(housing, -0.16, 0, colY0, colY0+colH, 0.108, 0.104, 16, true, true)
	mpkmAddFrustum(housing, 0.16, 0, colY0, colY0+colH, 0.108, 0.104, 16, true, true)
	// Dark vertical recessed side channels.
	mpkmAddBox(post, mpkmV3(-0.262, colY0+colH*0.5, 0), 0.014, colH*0.86, 0.055)
	mpkmAddBox(post, mpkmV3(0.262, colY0+colH*0.5, 0), 0.014, colH*0.86, 0.055)

	// Glowing LED status ring/halo crowning the top of the charger.
	crownY := colY0 + colH + 0.018
	mpkmAddTorus(glow, mpkmV3(0, crownY, 0), 0.145, 0.020, 24, 10, "y")
	// Rounded top cap dome above status ring.
	mpkmAddEllipsoid(housing, mpkmV3(0, crownY+0.012, 0), 0.19, 0.055, 0.12, 8, 16, true)

	// Front angled glass touchscreen + glowing UI panel.
	screenCenter := mpkmV3(0, 1.18, 0.118)
	mpkmAddRotBox(post, screenCenter, 0.26, 0.36, 0.022, -0.14, 0, 0)
	mpkmAddRotBox(glow, mpkmAdd(screenCenter, mpkmV3(0, 0.02, 0.012)), 0.20, 0.24, 0.008, -0.14, 0, 0)
	mpkmAddRotBox(glass, mpkmAdd(screenCenter, mpkmV3(0, 0.02, 0.018)), 0.22, 0.26, 0.006, -0.14, 0, 0)
	// RFID tap pad & status indicator bar below screen.
	mpkmAddBox(ind, mpkmV3(0, 0.94, 0.116), 0.18, 0.026, 0.012)
	mpkmAddBox(chrome, mpkmV3(0, 0.85, 0.114), 0.10, 0.06, 0.010)

	// Side-mounted charging plug holster and swept hanging charging cable loop.
	holsterPos := mpkmV3(0.275, 1.08, 0.02)
	mpkmAddTorus(chrome, holsterPos, 0.036, 0.010, 14, 8, "x")
	// Charging nozzle handle docked in holster.
	mpkmAddRotBox(post, mpkmV3(0.315, 1.07, 0.02), 0.075, 0.038, 0.044, 0, 0, -0.35)
	mpkmAddRotBox(chrome, mpkmV3(0.352, 1.02, 0.02), 0.028, 0.088, 0.034, 0, 0, 0.22)

	// Swept catenary charging cable hanging from lower side gland up to docked handle.
	cableSag := 0.34 + b.rng.rangeFloat(-0.03, 0.03)
	cablePts := []mpkmVec3{
		mpkmV3(0.265, 0.88, -0.02),
		mpkmV3(0.335, 0.72, -0.01),
		mpkmV3(0.365, cableSag+0.10, 0.00),
		mpkmV3(0.355, cableSag, 0.01),
		mpkmV3(0.335, cableSag+0.12, 0.02),
		mpkmV3(0.345, 0.76, 0.02),
		mpkmV3(0.352, 0.98, 0.02),
	}
	mpkmAddTubePath(post, cablePts, 0.014, 10)

	if b.opts.Solar {
		b.addSolarPanel(mpkmV3(0, crownY+0.055, 0), 0.42, 0.30, -0.38)
	}
}

func (b *mpkmBuilder) buildBarrier() {
	housing := &b.mats[mpkmMatHousing]
	post := &b.mats[mpkmMatPost]
	glass := &b.mats[mpkmMatGlass]
	ind := &b.mats[mpkmMatIndicator]
	chrome := &b.mats[mpkmMatChrome]
	glow := &b.mats[mpkmMatGlow]

	// Main barrier motor cabinet grounded at y = 0.
	mpkmAddBox(post, mpkmV3(0, 0.025, 0), 0.42, 0.050, 0.38)
	mpkmAddBox(housing, mpkmV3(0, 0.56, 0), 0.36, 1.02, 0.32)
	// Top overhanging service lid.
	mpkmAddBox(post, mpkmV3(0, 1.095, 0), 0.40, 0.050, 0.36)
	// Warning beacon light on top of motor cabinet.
	mpkmAddFrustum(chrome, 0, 0, 1.12, 1.15, 0.038, 0.034, 14, true, true)
	mpkmAddEllipsoid(glow, mpkmV3(0, 1.15, 0), 0.034, 0.045, 0.034, 6, 12, true)

	// Side ventilation louvers on front face of cabinet.
	for i := 0; i < 4; i++ {
		mpkmAddBox(post, mpkmV3(0, 0.28+float64(i)*0.055, 0.165), 0.22, 0.018, 0.012)
	}

	// Rotating pivot hub on +Z face of cabinet.
	pivotY := 0.86
	mpkmAddCylinderBetween(chrome, mpkmV3(0, pivotY, 0.155), mpkmV3(0, pivotY, 0.235), 0.058, 0.052, 16, true)
	mpkmAddBox(post, mpkmV3(0.08, pivotY, 0.215), 0.19, 0.092, 0.042)

	// Automated drop-arm boom extending along +X with alternating hazard stripes.
	// When expired=false (active/open), arm is slightly raised; when expired=true (closed), horizontal.
	armLen := 2.40
	stripeCount := 8
	segLen := armLen / float64(stripeCount)
	armPitch := 0.0
	if !b.opts.Expired {
		armPitch = 0.08 // subtle lift cue while remaining readable as a barrier gate
	}
	for i := 0; i < stripeCount; i++ {
		dist := 0.18 + (float64(i)+0.5)*segLen
		cx := dist * math.Cos(armPitch)
		cy := pivotY + dist*math.Sin(armPitch)
		target := housing
		if i%2 == 1 {
			target = post
		}
		mpkmAddRotBox(target, mpkmV3(cx, cy, 0.215), segLen-0.002, 0.072, 0.026, 0, 0, armPitch)
	}

	// LED strip / tip indicator at the far end of the boom.
	tipDist := 0.18 + armLen
	tipX := tipDist * math.Cos(armPitch)
	tipY := pivotY + tipDist*math.Sin(armPitch)
	mpkmAddRotBox(ind, mpkmV3(tipX+0.03, tipY, 0.215), 0.06, 0.076, 0.030, 0, 0, armPitch)

	// End support fork rest post grounded at y = 0 under the boom tip.
	restX := 2.45
	mpkmAddBox(post, mpkmV3(restX, 0.02, 0.215), 0.18, 0.04, 0.18)
	mpkmAddFrustum(post, restX, 0.215, 0.04, pivotY-0.05, 0.026, 0.024, 12, false, true)
	// Y-fork cradle at top of rest post.
	mpkmAddBox(chrome, mpkmV3(restX, pivotY-0.04, 0.215), 0.06, 0.022, 0.08)
	mpkmAddBox(chrome, mpkmV3(restX, pivotY-0.005, 0.182), 0.05, 0.065, 0.016)
	mpkmAddBox(chrome, mpkmV3(restX, pivotY-0.005, 0.248), 0.05, 0.065, 0.016)

	// Adjacent ticket dispenser pedestal on the driver side (-X), grounded at y = 0.
	pedX := -0.68
	mpkmAddBox(post, mpkmV3(pedX, 0.025, 0.08), 0.34, 0.050, 0.32)
	mpkmAddBox(housing, mpkmV3(pedX, 0.56, 0.08), 0.28, 1.02, 0.26)
	// Angled front ticket dispenser head.
	mpkmAddRotBox(post, mpkmV3(pedX, 1.06, 0.14), 0.28, 0.24, 0.18, -0.25, 0, 0)
	// Backlit status screen + glass cover + ticket button & slot.
	mpkmAddRotBox(glow, mpkmV3(pedX, 1.11, 0.228), 0.15, 0.075, 0.008, -0.25, 0, 0)
	mpkmAddRotBox(glass, mpkmV3(pedX, 1.11, 0.234), 0.16, 0.085, 0.006, -0.25, 0, 0)
	mpkmAddBox(ind, mpkmV3(pedX-0.055, 0.99, 0.225), 0.045, 0.045, 0.016)
	mpkmAddBox(chrome, mpkmV3(pedX+0.045, 0.99, 0.225), 0.085, 0.024, 0.014)

	if b.opts.Solar {
		b.addSolarPanel(mpkmV3(0, 1.14, -0.06), 0.36, 0.28, -0.40)
	}
}

func (b *mpkmBuilder) buildRetro() {
	housing := &b.mats[mpkmMatHousing]
	post := &b.mats[mpkmMatPost]
	glass := &b.mats[mpkmMatGlass]
	ind := &b.mats[mpkmMatIndicator]
	chrome := &b.mats[mpkmMatChrome]

	// Fluted vintage cast-iron base collar & slender post.
	mpkmAddFrustum(post, 0, 0, 0.0, 0.045, 0.095, 0.082, 16, true, true)
	mpkmAddFrustum(chrome, 0, 0, 0.045, 0.085, 0.068, 0.044, 16, false, true)
	postH := 0.88
	mpkmAddFrustum(post, 0, 0, 0.080, postH, 0.029, 0.029, 18, false, true)
	// Decorative chrome mid-post ring.
	mpkmAddTorus(chrome, mpkmV3(0, 0.52, 0), 0.032, 0.008, 16, 8, "y")

	// 1950s rounded teardrop/capsule housing.
	mpkmAddFrustum(chrome, 0, 0, postH-0.01, postH+0.045, 0.042, 0.056, 18, true, true)
	headCenterY := postH + 0.205
	mpkmAddEllipsoid(housing, mpkmV3(0, headCenterY, 0), 0.105, 0.185, 0.088, 12, 20, false)

	// Chrome wrap-around Art-Deco center band & dorsal fin crest.
	mpkmAddTorus(chrome, mpkmV3(0, headCenterY, 0), 0.102, 0.010, 20, 8, "y")
	mpkmAddEllipsoid(chrome, mpkmV3(0, headCenterY+0.175, 0), 0.014, 0.038, 0.055, 6, 12, true)

	// Large circular front & back recessed dial windows with chrome bezel rings.
	for _, zSign := range []float64{1.0, -1.0} {
		bezelZ := zSign * 0.076
		mpkmAddTorus(chrome, mpkmV3(0, headCenterY+0.035, bezelZ), 0.062, 0.010, 20, 8, "z")
		// Dial backing disc.
		mpkmAddCylinderBetween(post,
			mpkmV3(0, headCenterY+0.035, zSign*0.068),
			mpkmV3(0, headCenterY+0.035, zSign*0.074),
			0.056, 0.056, 18, true)
		// Domed clear glass dial lens.
		mpkmAddEllipsoid(glass, mpkmV3(0, headCenterY+0.035, zSign*0.078), 0.058, 0.058, 0.016, 8, 16, false)
	}

	// Vintage red VIOLATION/EXPIRED flag or green active dial needle inside window.
	if b.opts.Expired {
		mpkmAddBox(ind, mpkmV3(0, headCenterY+0.052, 0.079), 0.074, 0.034, 0.006)
		mpkmAddBox(ind, mpkmV3(0, headCenterY+0.052, -0.079), 0.074, 0.034, 0.006)
	} else {
		mpkmAddRotBox(ind, mpkmV3(0.012, headCenterY+0.038, 0.079), 0.056, 0.014, 0.006, 0, 0, 0.55)
		mpkmAddRotBox(ind, mpkmV3(-0.012, headCenterY+0.038, -0.079), 0.056, 0.014, 0.006, 0, 0, -0.55)
	}

	// Side-mounted mechanical chrome twist-crank handle (+X side).
	crankY := headCenterY - 0.035
	mpkmAddCylinderBetween(chrome, mpkmV3(0.090, crankY, 0), mpkmV3(0.132, crankY, 0), 0.018, 0.015, 12, true)
	handleAngle := -0.35 + b.rng.rangeFloat(-0.08, 0.08)
	mpkmAddRotBox(chrome, mpkmV3(0.138, crankY-0.022, 0.016), 0.018, 0.068, 0.020, handleAngle, 0, 0)
	// Teardrop knob grip at end of twist handle.
	mpkmAddEllipsoid(chrome, mpkmV3(0.150, crankY-0.050, 0.028), 0.016, 0.022, 0.016, 6, 10, false)

	// Chrome coin chute on upper-left (-X) side.
	mpkmAddRotBox(chrome, mpkmV3(-0.098, headCenterY+0.045, 0.015), 0.024, 0.046, 0.028, 0, 0, 0.25)

	if b.opts.Solar {
		b.addSolarPanel(mpkmV3(0, headCenterY+0.205, 0), 0.16, 0.13, -0.40)
	}
}

func mpkmHousingPalette(preset, color string, rng *mpkmRNG) (rgb [3]float64, rough, metal float32) {
	// Subtle deterministic tone variation per seed.
	jitter := rng.rangeFloat(-0.015, 0.015)
	clamp01 := func(v float64) float64 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}

	switch color {
	case "gray":
		rgb = [3]float64{0.34, 0.36, 0.39}
		rough, metal = 0.42, 0.45
	case "yellow":
		rgb = [3]float64{0.88, 0.68, 0.08}
		rough, metal = 0.34, 0.15
	case "blue":
		rgb = [3]float64{0.12, 0.34, 0.62}
		rough, metal = 0.32, 0.20
	case "rusted":
		rgb = [3]float64{0.46, 0.24, 0.14}
		rough, metal = 0.84, 0.32
	default: // silver
		switch preset {
		case "retro":
			// Classic 1950s chrome-and-teal finish when using default silver.
			rgb = [3]float64{0.18, 0.54, 0.56}
			rough, metal = 0.28, 0.35
		case "barrier":
			// Safety yellow default accent for barrier gates.
			rgb = [3]float64{0.90, 0.68, 0.06}
			rough, metal = 0.34, 0.18
		case "ev":
			// Clean urban satin aluminum-white for EV chargers.
			rgb = [3]float64{0.78, 0.81, 0.84}
			rough, metal = 0.26, 0.40
		default:
			rgb = [3]float64{0.68, 0.71, 0.74}
			rough, metal = 0.34, 0.72
		}
	}

	rgb[0] = clamp01(rgb[0] + jitter)
	rgb[1] = clamp01(rgb[1] + jitter)
	rgb[2] = clamp01(rgb[2] + jitter)
	return rgb, rough, metal
}

func mpkmBuildMaterials(opts mpkmOptions, rng *mpkmRNG) [mpkmMatCount]scenemodel.Material {
	hRGB, hRough, hMetal := mpkmHousingPalette(opts.Preset, opts.Color, rng)

	indColor := math3d.Vec4{X: 0.12, Y: 0.76, Z: 0.28, W: 1.0}
	indEmissive := math3d.Vec3{X: 0.04, Y: 0.24, Z: 0.08}
	glowColor := math3d.Vec4{X: 0.10, Y: 0.90, Z: 0.78, W: 1.0}
	glowEmissive := math3d.Vec3{X: 0.22, Y: 1.60, Z: 1.40}
	if opts.Expired {
		indColor = math3d.Vec4{X: 0.88, Y: 0.10, Z: 0.08, W: 1.0}
		indEmissive = math3d.Vec3{X: 0.30, Y: 0.03, Z: 0.02}
		glowColor = math3d.Vec4{X: 0.96, Y: 0.22, Z: 0.10, W: 1.0}
		glowEmissive = math3d.Vec3{X: 1.70, Y: 0.35, Z: 0.12}
	}

	postRough := float32(0.46)
	postRGB := [3]float32{0.44, 0.46, 0.48}
	if opts.Color == "rusted" {
		postRough = 0.76
		postRGB = [3]float32{0.38, 0.32, 0.28}
	}

	return [mpkmMatCount]scenemodel.Material{
		mpkmMatHousing: {
			Name:      "meter_housing",
			BaseColor: math3d.Vec4{X: float32(hRGB[0]), Y: float32(hRGB[1]), Z: float32(hRGB[2]), W: 1.0},
			Roughness: hRough,
			Metallic:  hMetal,
		},
		mpkmMatPost: {
			Name:      "meter_post",
			BaseColor: math3d.Vec4{X: postRGB[0], Y: postRGB[1], Z: postRGB[2], W: 1.0},
			Roughness: postRough,
			Metallic:  0.62,
		},
		mpkmMatGlass: {
			Name:         "meter_glass",
			BaseColor:    math3d.Vec4{X: 0.78, Y: 0.88, Z: 0.94, W: 0.36},
			Roughness:    0.08,
			Metallic:     0.05,
			Transmission: 0.65,
			IOR:          1.5,
			AlphaMode:    render3d.AlphaBlend,
		},
		mpkmMatIndicator: {
			Name:      "meter_indicator",
			BaseColor: indColor,
			Emissive:  indEmissive,
			Roughness: 0.32,
			Metallic:  0.08,
		},
		mpkmMatChrome: {
			Name:      "meter_chrome",
			BaseColor: math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.91, W: 1.0},
			Roughness: 0.15,
			Metallic:  0.94,
		},
		mpkmMatSolar: {
			Name:      "meter_solar",
			BaseColor: math3d.Vec4{X: 0.05, Y: 0.08, Z: 0.16, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.28,
		},
		mpkmMatGlow: {
			Name:      "meter_glow",
			BaseColor: glowColor,
			Emissive:  glowEmissive,
			Roughness: 0.20,
			Metallic:  0.05,
		},
	}
}

func mpkmBuild(opts mpkmOptions) (*scenemodel.Built, mpkmReport, error) {
	if !mpkmValidPreset(opts.Preset) {
		return nil, mpkmReport{}, fmt.Errorf("gen mesh parkingmeter: invalid style %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mpkmReport{}, fmt.Errorf("gen mesh parkingmeter: invalid scale %v", opts.Scale)
	}
	if !mpkmValidColor(opts.Color) {
		return nil, mpkmReport{}, fmt.Errorf("gen mesh parkingmeter: invalid color %q", opts.Color)
	}

	b := mpkmNewBuilder(opts)
	switch opts.Preset {
	case "classic":
		b.buildClassic()
	case "double":
		b.buildDouble()
	case "kiosk":
		b.buildKiosk()
	case "ev":
		b.buildEV()
	case "barrier":
		b.buildBarrier()
	case "retro":
		b.buildRetro()
	}

	// Compute unscaled minY, then scale uniformly and ground cleanly on y = 0.
	minY := math.Inf(1)
	for i := range b.mats {
		for _, v := range b.mats[i].positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	s := float32(opts.Scale)
	shiftY := float32(minY)
	for i := range b.mats {
		pos := b.mats[i].positions
		for j := range pos {
			pos[j].X *= s
			pos[j].Y = (pos[j].Y - shiftY) * s
			pos[j].Z *= s
		}
	}

	materials := mpkmBuildMaterials(opts, b.rng)
	parts := make([]scenemodel.Part, 0, mpkmMatCount)
	matNames := make([]string, 0, mpkmMatCount)
	for i := 0; i < mpkmMatCount; i++ {
		sm := &b.mats[i]
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   materials[i],
		})
		matNames = append(matNames, materials[i].Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("parking_meter")
	if err := root.AddChild(node); err != nil {
		return nil, mpkmReport{}, fmt.Errorf("gen mesh parkingmeter: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"parking_meter": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "parking_meter",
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

	rep := mpkmReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Expired:   opts.Expired,
		Solar:     opts.Solar,
		Color:     opts.Color,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mpkmCleanVec3(bMin),
		BoundsMax: mpkmCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpkmWriteGLB(outPath string, opts mpkmOptions) (mpkmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mpkmReport{}, errors.New("gen mesh parkingmeter: output path is required")
	}

	built, rep, err := mpkmBuild(opts)
	if err != nil {
		return mpkmReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpkmReport{}, fmt.Errorf("gen mesh parkingmeter: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpkmReport{}, fmt.Errorf("gen mesh parkingmeter: mkdir: %w", err)
	}
	if err := mpkmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpkmReport{}, fmt.Errorf("gen mesh parkingmeter: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mpkmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshparkingmeter-*.tmp")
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

func mpkmCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}
