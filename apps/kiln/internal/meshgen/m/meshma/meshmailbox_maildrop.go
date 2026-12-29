package meshma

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mmdrDefaultSeed  = int64(1)
	mmdrMinDim       = 0.15
	mmdrMaxDim       = 6.0
	mmdrMaxOpenAngle = 65.0
	mmdrCylSegs      = 24
	mmdrSmallCylSegs = 12
	mmdrArchSegs     = 14
)

type mmdrOptions struct {
	Style     string
	Width     float64
	Depth     float64
	Height    float64
	OpenAngle float64
	Seed      int64
}

type mmdrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	OpenAngle float64    `json:"openAngle"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmdrResult struct {
	clikit.Result
	mmdrReport
}

// mmdrStyles maps the -style values of gen mesh mailbox that build the Victorian pillar postbox, navy-blue street collection box and retro twin-slot Japanese postbox kiln gen mesh maildrop made, before it was merged into mailbox, to that builder's own style names.
var mmdrStyles = map[string]string{"victorian-pillar": "pillar", "navy-collection": "street", "retro-twin-slot": "japanese"}

// mmdrOnly are the flags that only the styles of the former gen mesh maildrop and gen mesh postboxprop read.
var mmdrOnly = []string{"width", "depth"}

// mmdrFlags are those styles' own flags.
type mmdrFlags struct {
	width float64
	depth float64
}

func (f *mmdrFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.width, "width", 0, "with -style victorian-pillar, navy-collection or retro-twin-slot, overall prop `width` in meters (0 uses style default; 0.15..6.0); with -style american, british or twin-slot, overall width along X (0 = style default; 0.25..2.0)")
	fs.Float64Var(&f.depth, "depth", 0, "with -style victorian-pillar, navy-collection or retro-twin-slot, overall prop `depth` in meters (0 uses style default; 0.15..6.0); with -style american, british or twin-slot, overall depth along Z (0 = style default; 0.25..2.0)")
}

// mmdrArgs are the mailbox flags those styles read besides their own.
type mmdrArgs struct {
	style     string
	height    float64
	openAngle float64
	seed      int64
	out       string
	asJSON    bool
	flags     mmdrFlags
}

func mmdrPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}

// mmdrRun builds -style victorian-pillar, navy-collection or retro-twin-slot with that builder's own defaults for the flags left unset: the style's own size, -open-angle 0 and -seed 1; -open-angle takes 0 to 65 degrees with them.
func mmdrRun(a *clikit.IO, set map[string]bool, v mmdrArgs) error {
	for _, name := range []string{"flag-up", "body-color", "post-color", "flag-color", "material"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	style := mmdrStyles[v.style]
	width, depth := v.flags.width, v.flags.depth
	height := mmdrPick(set, "height", v.height, 0)
	openAngle := mmdrPick(set, "open-angle", v.openAngle, 0)
	seed := mmdrPick(set, "seed", v.seed, mmdrDefaultSeed)

	if err := mmdrValidateDim("-width", width); err != nil {
		return err
	}
	if err := mmdrValidateDim("-depth", depth); err != nil {
		return err
	}
	if err := mmdrValidateDim("-height", height); err != nil {
		return err
	}
	if math.IsNaN(openAngle) || math.IsInf(openAngle, 0) || openAngle < 0 || openAngle > mmdrMaxOpenAngle {
		return clikit.Usagef("-open-angle must be in [0, %v] with -style %s, got %v", mmdrMaxOpenAngle, v.style, openAngle)
	}

	opts := mmdrOptions{
		Style:     style,
		Width:     width,
		Depth:     depth,
		Height:    height,
		OpenAngle: openAngle,
		Seed:      seed,
	}

	rep, err := mmdrWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mmdrResult{
		Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmailbox"},
		mmdrReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, open=%.1fdeg, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.OpenAngle,
			rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func mmdrValidStyle(style string) bool {
	switch style {
	case "pillar", "street", "japanese":
		return true
	default:
		return false
	}
}

func mmdrValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("%s must be finite, got %v", name, v)
	}
	if v == 0 {
		return nil
	}
	if v < mmdrMinDim || v > mmdrMaxDim {
		return clikit.Usagef("%s must be 0 or in [%v, %v], got %v", name, mmdrMinDim, mmdrMaxDim, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mmdrRNG struct {
	state uint64
}

func mmdrNewRNG(seed int64) *mmdrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmdrRNG{state: s}
}

func (r *mmdrRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmdrRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mmdrRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// PBR Material Palette
// -----------------------------------------------------------------------------

type mmdrMatSpec struct {
	color     [3]float32
	roughness float32
	metallic  float32
}

type mmdrPalette struct {
	body    mmdrMatSpec
	base    mmdrMatSpec
	trim    mmdrMatSpec
	placard mmdrMatSpec
	chrome  mmdrMatSpec
	dark    mmdrMatSpec
}

func mmdrPaletteForStyle(style string, rng *mmdrRNG) mmdrPalette {
	// Subtle deterministic finish wear from seed.
	wear := float32(rng.rangeF(-0.025, 0.025))
	clamp01 := func(v float32) float32 {
		if v < 0.02 {
			return 0.02
		}
		if v > 0.98 {
			return 0.98
		}
		return v
	}

	switch style {
	case "street":
		return mmdrPalette{
			body:    mmdrMatSpec{color: [3]float32{0.06, 0.16, 0.39}, roughness: clamp01(0.30 + wear), metallic: 0.36},
			base:    mmdrMatSpec{color: [3]float32{0.10, 0.12, 0.16}, roughness: clamp01(0.68 + wear), metallic: 0.52},
			trim:    mmdrMatSpec{color: [3]float32{0.76, 0.60, 0.25}, roughness: clamp01(0.34 + wear), metallic: 0.84},
			placard: mmdrMatSpec{color: [3]float32{0.93, 0.93, 0.91}, roughness: clamp01(0.36 + wear), metallic: 0.02},
			chrome:  mmdrMatSpec{color: [3]float32{0.83, 0.85, 0.88}, roughness: clamp01(0.18 + wear), metallic: 0.94},
			dark:    mmdrMatSpec{color: [3]float32{0.04, 0.04, 0.05}, roughness: 0.90, metallic: 0.10},
		}
	case "japanese":
		return mmdrPalette{
			body:    mmdrMatSpec{color: [3]float32{0.79, 0.06, 0.07}, roughness: clamp01(0.20 + wear), metallic: 0.24},
			base:    mmdrMatSpec{color: [3]float32{0.12, 0.13, 0.14}, roughness: clamp01(0.64 + wear), metallic: 0.54},
			trim:    mmdrMatSpec{color: [3]float32{0.80, 0.63, 0.24}, roughness: clamp01(0.30 + wear), metallic: 0.86},
			placard: mmdrMatSpec{color: [3]float32{0.95, 0.95, 0.93}, roughness: clamp01(0.32 + wear), metallic: 0.02},
			chrome:  mmdrMatSpec{color: [3]float32{0.85, 0.87, 0.90}, roughness: clamp01(0.16 + wear), metallic: 0.95},
			dark:    mmdrMatSpec{color: [3]float32{0.04, 0.04, 0.05}, roughness: 0.90, metallic: 0.10},
		}
	default: // pillar
		return mmdrPalette{
			body:    mmdrMatSpec{color: [3]float32{0.72, 0.07, 0.08}, roughness: clamp01(0.24 + wear), metallic: 0.26},
			base:    mmdrMatSpec{color: [3]float32{0.09, 0.09, 0.10}, roughness: clamp01(0.74 + wear), metallic: 0.44},
			trim:    mmdrMatSpec{color: [3]float32{0.80, 0.62, 0.23}, roughness: clamp01(0.28 + wear), metallic: 0.90},
			placard: mmdrMatSpec{color: [3]float32{0.94, 0.93, 0.89}, roughness: clamp01(0.38 + wear), metallic: 0.02},
			chrome:  mmdrMatSpec{color: [3]float32{0.82, 0.84, 0.87}, roughness: clamp01(0.20 + wear), metallic: 0.93},
			dark:    mmdrMatSpec{color: [3]float32{0.04, 0.04, 0.05}, roughness: 0.90, metallic: 0.10},
		}
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Helpers
// -----------------------------------------------------------------------------

type mmdrMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mmdrParts struct {
	body    *mmdrMesh
	base    *mmdrMesh
	trim    *mmdrMesh
	placard *mmdrMesh
	chrome  *mmdrMesh
	dark    *mmdrMesh
}

func mmdrNewParts() *mmdrParts {
	return &mmdrParts{
		body:    &mmdrMesh{},
		base:    &mmdrMesh{},
		trim:    &mmdrMesh{},
		placard: &mmdrMesh{},
		chrome:  &mmdrMesh{},
		dark:    &mmdrMesh{},
	}
}

func mmdrNormalize(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

func (m *mmdrMesh) addVert(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, mmdrNormalize(nx, ny, nz))
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmdrMesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmdrMesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func mmdrRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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

// mmdrAddOrientedBox appends a box centered at (cx, cy, cz) with dimensions (sx, sy, sz)
// rotated by Euler angles (rx, ry, rz) in radians.
func mmdrAddOrientedBox(m *mmdrMesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	type face struct {
		n [3]float64
		v [4][3]float64
		u [4][2]float64
	}
	faces := []face{
		// +Z front
		{
			n: [3]float64{0, 0, 1},
			v: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			u: [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
		},
		// -Z back
		{
			n: [3]float64{0, 0, -1},
			v: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			u: [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
		},
		// +X right
		{
			n: [3]float64{1, 0, 0},
			v: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			u: [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
		},
		// -X left
		{
			n: [3]float64{-1, 0, 0},
			v: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			u: [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
		},
		// +Y top
		{
			n: [3]float64{0, 1, 0},
			v: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			u: [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
		},
		// -Y bottom
		{
			n: [3]float64{0, -1, 0},
			v: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			u: [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
		},
	}

	for _, f := range faces {
		nx, ny, nz := mmdrRotateXYZ(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		var q [4]uint32
		for i := 0; i < 4; i++ {
			vx, vy, vz := mmdrRotateXYZ(f.v[i][0], f.v[i][1], f.v[i][2], rx, ry, rz)
			q[i] = m.addVert(cx+vx, cy+vy, cz+vz, nx, ny, nz, f.u[i][0], f.u[i][1])
		}
		m.addQuad(q[0], q[1], q[2], q[3])
	}
}

func mmdrAddBox(m *mmdrMesh, cx, cy, cz, sx, sy, sz float64) {
	mmdrAddOrientedBox(m, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

// mmdrAddChamferBox appends a vertical prism with 45-degree chamfered vertical corners.
func mmdrAddChamferBox(m *mmdrMesh, cx, cy, cz, sx, sy, sz, bevel float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	b := math.Min(bevel, math.Min(hx, hz)*0.45)
	if b <= 1e-5 {
		mmdrAddBox(m, cx, cy, cz, sx, sy, sz)
		return
	}

	// 8-vertex CCW profile in XZ plane (viewed from +Y looking down, X right, Z forward).
	ring := [8][2]float64{
		{-hx + b, hz},
		{hx - b, hz},
		{hx, hz - b},
		{hx, -hz + b},
		{hx - b, -hz},
		{-hx + b, -hz},
		{-hx, -hz + b},
		{-hx, hz - b},
	}

	yBot, yTop := cy-hy, cy+hy
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		x0, z0 := ring[i][0], ring[i][1]
		x1, z1 := ring[j][0], ring[j][1]
		dx, dz := x1-x0, z1-z0
		// Outward normal for CCW ring in XZ (Y-up): (dz, 0, -dx) -> check for front edge (+X, 0): (0, 0, +1) needs (-dz, 0, dx)
		nx, nz := -dz, dx
		u0, u1 := float64(i)/8.0, float64(i+1)/8.0
		v0 := m.addVert(cx+x0, yBot, cz+z0, nx, 0, nz, u0, 0)
		v1 := m.addVert(cx+x1, yBot, cz+z1, nx, 0, nz, u1, 0)
		v2 := m.addVert(cx+x1, yTop, cz+z1, nx, 0, nz, u1, 1)
		v3 := m.addVert(cx+x0, yTop, cz+z0, nx, 0, nz, u0, 1)
		m.addQuad(v0, v1, v2, v3)
	}

	// Top cap (+Y)
	topCenter := m.addVert(cx, yTop, cz, 0, 1, 0, 0.5, 0.5)
	topRing := make([]uint32, 8)
	for i := 0; i < 8; i++ {
		u := 0.5 + ring[i][0]/sx
		v := 0.5 - ring[i][1]/sz
		topRing[i] = m.addVert(cx+ring[i][0], yTop, cz+ring[i][1], 0, 1, 0, u, v)
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		m.addTri(topCenter, topRing[i], topRing[j])
	}

	// Bottom cap (-Y)
	botCenter := m.addVert(cx, yBot, cz, 0, -1, 0, 0.5, 0.5)
	botRing := make([]uint32, 8)
	for i := 0; i < 8; i++ {
		u := 0.5 + ring[i][0]/sx
		v := 0.5 + ring[i][1]/sz
		botRing[i] = m.addVert(cx+ring[i][0], yBot, cz+ring[i][1], 0, -1, 0, u, v)
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		m.addTri(botCenter, botRing[j], botRing[i])
	}
}

// mmdrAddCylinder appends a vertical cylinder or frustum from y0 to y0+height.
func mmdrAddCylinder(m *mmdrMesh, cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 || height <= 0 {
		return
	}
	y1 := y0 + height
	dr := rBot - rTop
	slopeLen := math.Hypot(height, dr)
	ny := dr / slopeLen
	nr := height / slopeLen

	// Side wall
	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, nz := ca*nr, sa*nr
		m.addVert(cx+rBot*ca, y0, cz+rBot*sa, nx, ny, nz, u, 0)
		m.addVert(cx+rTop*ca, y1, cz+rTop*sa, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := baseIdx + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		// Outward CCW: a -> c -> d -> b (since angle increases from +X toward +Z, wait: +X to +Z is CW from +Y! Let's check:
		// cross((c-a), (b-a)) at ang=0: c-a=(0, 0, +d), b-a=(0, +h, 0), cross = (-h*d, 0, 0) inward!
		// So outward CCW is a -> b -> d and a -> d -> c!
		m.addQuad(a, b, d, c)
	}

	// Top cap (+Y)
	if capTop && rTop > 1e-6 {
		center := m.addVert(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVert(cx+rTop*ca, y1, cz+rTop*sa, 0, 1, 0, 0.5+0.5*ca, 0.5-0.5*sa)
		}
		for i := 0; i < segs; i++ {
			// From +Y looking down, increasing ang goes +X -> +Z which is CW, so CCW is (center, i+1, i).
			m.addTri(center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	// Bottom cap (-Y)
	if capBot && rBot > 1e-6 {
		center := m.addVert(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVert(cx+rBot*ca, y0, cz+rBot*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// mmdrAddLathe revolves a 2D (radius, y) profile around the vertical axis at (cx, cz).
// Profile points should run bottom-to-top with non-negative radii.
func mmdrAddLathe(m *mmdrMesh, cx, cz float64, profile [][2]float64, segs int) {
	n := len(profile)
	if n < 2 || segs < 3 {
		return
	}

	// Compute cumulative arc length for V coordinate.
	arc := make([]float64, n)
	for i := 1; i < n; i++ {
		arc[i] = arc[i-1] + math.Hypot(profile[i][0]-profile[i-1][0], profile[i][1]-profile[i-1][1])
	}
	totalArc := arc[n-1]
	if totalArc < 1e-6 {
		totalArc = 1
	}

	// Compute per-ring radial/vertical outward normals.
	ringN := make([][2]float64, n)
	for i := 0; i < n; i++ {
		var dr, dy float64
		switch {
		case i == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case i == n-1:
			dr = profile[n-1][0] - profile[n-2][0]
			dy = profile[n-1][1] - profile[n-2][1]
		default:
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		// Tangent is (dr, dy) going up; outward normal is (dy, -dr).
		nr, ny := dy, -dr
		l := math.Hypot(nr, ny)
		if l < 1e-9 {
			nr, ny = 0, 1
		} else {
			nr, ny = nr/l, ny/l
		}
		ringN[i] = [2]float64{nr, ny}
	}

	baseIdx := uint32(len(m.positions))
	stride := uint32(segs + 1)
	for row := 0; row < n; row++ {
		r, y := profile[row][0], profile[row][1]
		nr, ny := ringN[row][0], ringN[row][1]
		vCoord := arc[row] / totalArc
		for col := 0; col <= segs; col++ {
			u := float64(col) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVert(cx+r*ca, y, cz+r*sa, nr*ca, ny, nr*sa, u, vCoord)
		}
	}

	for row := 0; row < n-1; row++ {
		for col := 0; col < segs; col++ {
			a := baseIdx + uint32(row)*stride + uint32(col)
			b := a + stride
			c := a + 1
			d := b + 1
			m.addQuad(a, b, d, c)
		}
	}
}

// mmdrAddTorusRing adds a horizontal decorative torus ring centered at (cx, cy, cz).
func mmdrAddTorusRing(m *mmdrMesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 4 {
		return
	}
	baseIdx := uint32(len(m.positions))
	stride := uint32(minSegs + 1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + minorR*sp
			pz := cz + r*st
			nx := cp * ct
			ny := sp
			nz := cp * st
			m.addVert(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := a + 1
			c := a + stride
			d := c + 1
			m.addQuad(a, b, d, c)
		}
	}
}

// mmdrAddArchRoof adds a barrel-vaulted arched roof prism spanning along Z (front-to-back)
// or X (left-to-right). When alongZ is true, the arch curves across X (width) and extrudes along Z (depth).
func mmdrAddArchRoof(m *mmdrMesh, cx, y0, cz, width, depth, archH float64, segs int, alongZ bool) {
	if segs < 2 || width <= 0 || depth <= 0 || archH <= 0 {
		return
	}
	hw, hd := width*0.5, depth*0.5

	// Profile points along the arch from -1 to +1.
	type pt struct{ s, y, ns, ny float64 }
	pts := make([]pt, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := math.Pi * (1.0 - t) // pi to 0 -> cos goes -1 to +1, sin goes 0 -> 1 -> 0
		s := math.Cos(ang)
		y := math.Sin(ang) * archH
		// Derivative wrt ang: ds/dang = -sin(ang), dy/dang = cos(ang)*archH.
		// Outward normal proportional to (cos(ang)*archH, sin(ang)).
		span := hw
		if !alongZ {
			span = hd
		}
		ns := math.Cos(ang) * archH
		ny := math.Sin(ang) * span
		l := math.Hypot(ns, ny)
		if l < 1e-9 {
			ns, ny = 0, 1
		} else {
			ns, ny = ns/l, ny/l
		}
		pts[i] = pt{s: s * span, y: y0 + y, ns: ns, ny: ny}
	}

	if alongZ {
		// Extrude along Z from -hd to +hd.
		z0, z1 := cz-hd, cz+hd
		base := uint32(len(m.positions))
		for i, p := range pts {
			u := float64(i) / float64(segs)
			m.addVert(cx+p.s, p.y, z0, p.ns, p.ny, 0, u, 0)
			m.addVert(cx+p.s, p.y, z1, p.ns, p.ny, 0, u, 1)
		}
		for i := 0; i < segs; i++ {
			a := base + uint32(i*2)
			b := a + 1
			c := a + 2
			d := a + 3
			m.addQuad(a, b, d, c)
		}
		// Front (+Z) gable
		fCenter := m.addVert(cx, y0, z1, 0, 0, 1, 0.5, 0)
		fRing := make([]uint32, segs+1)
		for i, p := range pts {
			fRing[i] = m.addVert(cx+p.s, p.y, z1, 0, 0, 1, 0.5+p.s/width, (p.y-y0)/archH)
		}
		for i := 0; i < segs; i++ {
			m.addTri(fCenter, fRing[i+1], fRing[i])
		}
		// Back (-Z) gable
		bCenter := m.addVert(cx, y0, z0, 0, 0, -1, 0.5, 0)
		bRing := make([]uint32, segs+1)
		for i, p := range pts {
			bRing[i] = m.addVert(cx+p.s, p.y, z0, 0, 0, -1, 0.5-p.s/width, (p.y-y0)/archH)
		}
		for i := 0; i < segs; i++ {
			m.addTri(bCenter, bRing[i], bRing[i+1])
		}
		// Underside (-Y)
		u0 := m.addVert(cx-hw, y0, z0, 0, -1, 0, 0, 0)
		u1 := m.addVert(cx+hw, y0, z0, 0, -1, 0, 1, 0)
		u2 := m.addVert(cx+hw, y0, z1, 0, -1, 0, 1, 1)
		u3 := m.addVert(cx-hw, y0, z1, 0, -1, 0, 0, 1)
		m.addQuad(u0, u1, u2, u3)
	} else {
		// Arch curves across Z (depth), extrudes along X (width).
		x0, x1 := cx-hw, cx+hw
		base := uint32(len(m.positions))
		for i, p := range pts {
			u := float64(i) / float64(segs)
			m.addVert(x0, p.y, cz+p.s, 0, p.ny, p.ns, 0, u)
			m.addVert(x1, p.y, cz+p.s, 0, p.ny, p.ns, 1, u)
		}
		for i := 0; i < segs; i++ {
			a := base + uint32(i*2)
			b := a + 1
			c := a + 2
			d := a + 3
			m.addQuad(a, c, d, b)
		}
		// Right (+X) gable
		rCenter := m.addVert(x1, y0, cz, 1, 0, 0, 0.5, 0)
		rRing := make([]uint32, segs+1)
		for i, p := range pts {
			rRing[i] = m.addVert(x1, p.y, cz+p.s, 1, 0, 0, 0.5-p.s/depth, (p.y-y0)/archH)
		}
		for i := 0; i < segs; i++ {
			m.addTri(rCenter, rRing[i], rRing[i+1])
		}
		// Left (-X) gable
		lCenter := m.addVert(x0, y0, cz, -1, 0, 0, 0.5, 0)
		lRing := make([]uint32, segs+1)
		for i, p := range pts {
			lRing[i] = m.addVert(x0, p.y, cz+p.s, -1, 0, 0, 0.5+p.s/depth, (p.y-y0)/archH)
		}
		for i := 0; i < segs; i++ {
			m.addTri(lCenter, lRing[i+1], lRing[i])
		}
		// Underside (-Y)
		u0 := m.addVert(x0, y0, cz-hd, 0, -1, 0, 0, 0)
		u1 := m.addVert(x1, y0, cz-hd, 0, -1, 0, 1, 0)
		u2 := m.addVert(x1, y0, cz+hd, 0, -1, 0, 1, 1)
		u3 := m.addVert(x0, y0, cz+hd, 0, -1, 0, 0, 1)
		m.addQuad(u0, u1, u2, u3)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Iconic British Victorian Red Pillar Postbox
// -----------------------------------------------------------------------------

func mmdrBuildPillar(opts mmdrOptions, rng *mmdrRNG, p *mmdrParts) {
	// Subtle seed-driven finial height variation.
	finialScale := rng.rangeF(0.94, 1.06)

	// 1. Black stepped cast-iron base plinth (y = 0.00 .. 0.30).
	baseProfile := [][2]float64{
		{0.001, 0.00},
		{0.275, 0.00},
		{0.275, 0.045},
		{0.262, 0.062},
		{0.248, 0.072},
		{0.248, 0.235},
		{0.258, 0.248},
		{0.258, 0.268},
		{0.238, 0.285},
		{0.230, 0.300},
	}
	mmdrAddLathe(p.base, 0, 0, baseProfile, mmdrCylSegs)

	// Four ground anchor bolt heads around the lower plinth flange.
	for i := 0; i < 4; i++ {
		ang := (float64(i)*0.5 + 0.25) * math.Pi
		bx := math.Cos(ang) * 0.262
		bz := math.Sin(ang) * 0.262
		mmdrAddCylinder(p.chrome, bx, 0.045, bz, 0.011, 0.011, 0.014, 6, false, true)
	}

	// 2. Main cylindrical crimson cast-iron body (y = 0.30 .. 1.24).
	bodyR := 0.222
	mmdrAddCylinder(p.body, 0, 0.30, 0, bodyR, bodyR, 0.94, mmdrCylSegs, true, true)
	// Decorative cast-iron waist and neck torus moldings.
	mmdrAddTorusRing(p.body, 0, 0.315, 0, bodyR+0.004, 0.011, mmdrCylSegs, 8)
	mmdrAddTorusRing(p.body, 0, 1.225, 0, bodyR+0.005, 0.012, mmdrCylSegs, 8)

	// 3. Domed overhanging rain cap with turned finial (y = 1.23 .. 1.56).
	capProfile := [][2]float64{
		{0.220, 1.230},
		{0.285, 1.230}, // wide overhanging rain brim
		{0.290, 1.245},
		{0.282, 1.265},
		{0.258, 1.280}, // stepped cornice
		{0.246, 1.298},
		{0.236, 1.325},
		{0.214, 1.360},
		{0.176, 1.396},
		{0.124, 1.426},
		{0.068, 1.446},
		{0.036, 1.456},
	}
	mmdrAddLathe(p.body, 0, 0, capProfile, mmdrCylSegs)

	// Turned brass-accented finial at the apex of the dome.
	finBase := 1.454
	finProfile := [][2]float64{
		{0.044, finBase},
		{0.046, finBase + 0.014*finialScale},
		{0.026, finBase + 0.028*finialScale},
		{0.036, finBase + 0.056*finialScale},
		{0.032, finBase + 0.080*finialScale},
		{0.016, finBase + 0.100*finialScale},
		{0.001, finBase + 0.112*finialScale},
	}
	mmdrAddLathe(p.trim, 0, 0, finProfile, 16)

	// 4. Recessed brass-trimmed letter slot hood on front (+Z, y ~ 1.07).
	slotY := 1.07
	slotW := 0.225
	slotH := 0.068
	// Outer crimson cast hood housing protruding from cylinder front.
	mmdrAddBox(p.body, 0, slotY+0.006, bodyR+0.014, slotW+0.048, slotH+0.046, 0.062)
	// Angled overhanging rain visor cap above slot.
	mmdrAddOrientedBox(p.body, 0, slotY+0.038, bodyR+0.038, slotW+0.058, 0.016, 0.068, 0.34, 0, 0)
	// Burnished brass rectangular aperture frame around the mail slot.
	frameZ := bodyR + 0.046
	barT := 0.011
	mmdrAddBox(p.trim, 0, slotY+slotH*0.5, frameZ, slotW+barT*2, barT, 0.014)
	mmdrAddBox(p.trim, 0, slotY-slotH*0.5, frameZ, slotW+barT*2, barT, 0.014)
	mmdrAddBox(p.trim, -slotW*0.5-barT*0.5, slotY, frameZ, barT, slotH, 0.014)
	mmdrAddBox(p.trim, slotW*0.5+barT*0.5, slotY, frameZ, barT, slotH, 0.014)
	// Dark recessed interior cavity behind the slot.
	mmdrAddBox(p.dark, 0, slotY, frameZ-0.006, slotW-0.004, slotH-0.006, 0.012)
	// Hinged brass inner letter flap (tilts inward by openAngle).
	flapRad := opts.OpenAngle * math.Pi / 180.0
	hingeY := slotY + slotH*0.42
	hingeZ := frameZ - 0.002
	flapH := slotH * 0.80
	flapCY := hingeY - math.Cos(flapRad)*flapH*0.5
	flapCZ := hingeZ - math.Sin(flapRad)*flapH*0.5
	mmdrAddOrientedBox(p.trim, 0, flapCY, flapCZ, slotW-0.014, flapH, 0.008, -flapRad, 0, 0)

	// 5. Front collection-times plaque (y ~ 0.84) with brass bezel.
	plaqueY := 0.84
	plaqueW := 0.175
	plaqueH := 0.215
	plaqueZ := bodyR + 0.010
	// Raised brass bezel frame.
	mmdrAddBox(p.trim, 0, plaqueY, plaqueZ, plaqueW+0.022, plaqueH+0.022, 0.022)
	// White enamel schedule card face.
	mmdrAddBox(p.placard, 0, plaqueY, plaqueZ+0.009, plaqueW, plaqueH, 0.010)
	// Subtle brass header divider and next-collection indicator bar.
	mmdrAddBox(p.trim, 0, plaqueY+0.056, plaqueZ+0.015, plaqueW-0.016, 0.008, 0.004)
	mmdrAddBox(p.body, 0, plaqueY-0.068, plaqueZ+0.015, plaqueW*0.58, 0.024, 0.005)

	// 6. Keyed front service door (y = 0.35 .. 0.70) + royal cipher medallion relief.
	doorY := 0.525
	doorW := 0.225
	doorH := 0.340
	doorZ := bodyR + 0.006
	// Raised door leaf panel.
	mmdrAddBox(p.body, 0, doorY, doorZ, doorW, doorH, 0.020)
	// Left vertical cast-iron barrel hinges.
	mmdrAddCylinder(p.body, -doorW*0.5-0.006, doorY+0.075, doorZ+0.008, 0.010, 0.010, 0.055, mmdrSmallCylSegs, true, true)
	mmdrAddCylinder(p.body, -doorW*0.5-0.006, doorY-0.130, doorZ+0.008, 0.010, 0.010, 0.055, mmdrSmallCylSegs, true, true)
	// Right brass keyhole escutcheon plate and chrome lock cylinder.
	mmdrAddBox(p.trim, doorW*0.34, doorY+0.015, doorZ+0.012, 0.032, 0.064, 0.008)
	mmdrAddOrientedBox(p.chrome, doorW*0.34, doorY+0.015, doorZ+0.017, 0.016, 0.016, 0.010, 0, 0, 0)
	mmdrAddBox(p.dark, doorW*0.34, doorY+0.015, doorZ+0.023, 0.004, 0.010, 0.003)
	// Ornamental brass crest medallion centered on the door.
	mmdrAddOrientedBox(p.trim, 0, doorY+0.055, doorZ+0.012, 0.068, 0.068, 0.008, 0, 0, math.Pi*0.25)
	mmdrAddBox(p.trim, 0, doorY+0.055, doorZ+0.014, 0.044, 0.044, 0.008)
}

// -----------------------------------------------------------------------------
// Style 2: Classic American Navy-Blue 4-Legged Street Collection Box
// -----------------------------------------------------------------------------

func mmdrBuildStreet(opts mmdrOptions, rng *mmdrRNG, p *mmdrParts) {
	legSpread := rng.rangeF(0.012, 0.020)

	cabW := 0.50
	cabD := 0.48
	legH := 0.30
	cabH := 0.78
	roofY := legH + cabH // 1.08
	archH := 0.20        // total height ~ 1.28

	// 1. Four corner steel legs with footpads and anchor bolts (y = 0.00 .. 0.32).
	legOffX := cabW*0.5 - 0.042
	legOffZ := cabD*0.5 - 0.042
	corners := [4][2]float64{
		{-1, 1},
		{1, 1},
		{1, -1},
		{-1, -1},
	}
	for _, c := range corners {
		sx, sz := c[0], c[1]
		topX, topZ := sx*legOffX, sz*legOffZ
		botX, botZ := topX+sx*legSpread, topZ+sz*legSpread
		midX, midZ := (topX+botX)*0.5, (topZ+botZ)*0.5
		tiltZ := -sx * math.Atan2(legSpread, legH)
		tiltX := sz * math.Atan2(legSpread, legH)

		// Leg column.
		mmdrAddOrientedBox(p.base, midX, legH*0.5+0.01, midZ, 0.046, legH+0.02, 0.046, tiltX, 0, tiltZ)
		// Heavy square footplate grounded at y=0.
		mmdrAddBox(p.base, botX, 0.011, botZ, 0.092, 0.022, 0.092)
		// Two chrome hex anchor bolts per footpad.
		mmdrAddCylinder(p.chrome, botX-sx*0.024, 0.022, botZ+sz*0.022, 0.008, 0.008, 0.012, 6, false, true)
		mmdrAddCylinder(p.chrome, botX+sx*0.024, 0.022, botZ-sz*0.022, 0.008, 0.008, 0.012, 6, false, true)
	}
	// Under-cabinet base frame rails connecting the 4 legs.
	mmdrAddBox(p.base, 0, legH-0.015, 0, cabW-0.02, 0.036, cabD-0.02)

	// 2. Main navy-blue sheet-steel cabinet enclosure (y = 0.30 .. 1.08).
	mmdrAddChamferBox(p.body, 0, legH+cabH*0.5, 0, cabW, cabH, cabD, 0.024)
	// Lower horizontal drip-rail skirt.
	mmdrAddBox(p.body, 0, legH+0.018, 0, cabW+0.018, 0.026, cabD+0.018)
	// Recessed/raised stiffening side panels on left (-X) and right (+X).
	mmdrAddBox(p.body, -cabW*0.5-0.005, legH+cabH*0.48, 0, 0.010, cabH*0.72, cabD*0.74)
	mmdrAddBox(p.body, cabW*0.5+0.005, legH+cabH*0.48, 0, 0.010, cabH*0.72, cabD*0.74)
	// White/silver horizontal accent stripe band wrapping cabinet waist.
	mmdrAddBox(p.placard, 0, legH+0.12, 0, cabW+0.006, 0.028, cabD+0.006)

	// 3. Arched rain-hood roof canopy (y = 1.08 .. 1.28) with overhanging front & rear eaves.
	mmdrAddArchRoof(p.body, 0, roofY, 0, cabW+0.044, cabD+0.095, archH, mmdrArchSegs, false)
	// Subtle side rain-drip trim strips along roof eaves.
	mmdrAddBox(p.body, -(cabW*0.5 + 0.024), roofY+0.008, 0, 0.012, 0.022, cabD+0.098)
	mmdrAddBox(p.body, cabW*0.5+0.024, roofY+0.008, 0, 0.012, 0.022, cabD+0.098)

	// 4. Front pull-down letter chute with chrome pull handle (y ~ 0.94, +Z face).
	chuteW := 0.36
	chuteH := 0.145
	chuteY := roofY - 0.115
	frontZ := cabD * 0.5
	// Side rain-guard cheeks flanking the chute.
	mmdrAddBox(p.body, -chuteW*0.5-0.014, chuteY+0.010, frontZ+0.036, 0.022, chuteH+0.030, 0.072)
	mmdrAddBox(p.body, chuteW*0.5+0.014, chuteY+0.010, frontZ+0.036, 0.022, chuteH+0.030, 0.072)
	// Upper rain visor lip above chute.
	mmdrAddOrientedBox(p.body, 0, chuteY+chuteH*0.5+0.020, frontZ+0.048, chuteW+0.056, 0.018, 0.088, 0.26, 0, 0)
	// Dark interior chute baffle cavity.
	mmdrAddBox(p.dark, 0, chuteY, frontZ+0.006, chuteW-0.010, chuteH-0.010, 0.016)

	// Hinged pull-down letter chute door (pivots outward from its bottom hinge by openAngle).
	baseTilt := 0.18 // slight forward-leaning rest angle
	openRad := baseTilt + opts.OpenAngle*math.Pi/180.0
	hingeY := chuteY - chuteH*0.5
	hingeZ := frontZ + 0.016
	doorCY := hingeY + math.Cos(openRad)*chuteH*0.5
	doorCZ := hingeZ + math.Sin(openRad)*chuteH*0.5
	mmdrAddOrientedBox(p.body, 0, doorCY, doorCZ, chuteW-0.008, chuteH, 0.022, openRad, 0, 0)

	// Chrome pull-down handle bar + two standoffs attached to upper part of chute door.
	handleDist := chuteH * 0.78
	handleOffOut := 0.036
	hY := hingeY + math.Cos(openRad)*handleDist + math.Sin(openRad)*handleOffOut
	hZ := hingeZ + math.Sin(openRad)*handleDist - math.Cos(openRad)*handleOffOut
	// Wait: outward normal of rotated door (+Z rotated by +rx around X):
	// mmdrRotateXYZ(0, 0, 1, openRad, 0, 0) -> y' = -sin(openRad), z' = cos(openRad).
	// And local +Y rotated by +openRad -> y' = cos(openRad), z' = sin(openRad).
	// So outward offset along normal is (0, -sin*out, +cos*out).
	hY = hingeY + math.Cos(openRad)*handleDist - math.Sin(openRad)*handleOffOut
	hZ = hingeZ + math.Sin(openRad)*handleDist + math.Cos(openRad)*handleOffOut
	mmdrAddOrientedBox(p.chrome, 0, hY, hZ, chuteW*0.64, 0.016, 0.016, openRad, 0, 0)
	// Two handle standoffs connecting bar to chute door.
	standOut := handleOffOut * 0.5
	sY := hingeY + math.Cos(openRad)*handleDist - math.Sin(openRad)*standOut
	sZ := hingeZ + math.Sin(openRad)*handleDist + math.Cos(openRad)*standOut
	mmdrAddOrientedBox(p.chrome, -chuteW*0.26, sY, sZ, 0.018, 0.018, handleOffOut, openRad, 0, 0)
	mmdrAddOrientedBox(p.chrome, chuteW*0.26, sY, sZ, 0.018, 0.018, handleOffOut, openRad, 0, 0)

	// 5. White schedule placard & brass/metal frame on front face below chute.
	schedY := legH + 0.40
	schedW := 0.24
	schedH := 0.20
	mmdrAddBox(p.trim, 0, schedY, frontZ+0.008, schedW+0.020, schedH+0.020, 0.014)
	mmdrAddBox(p.placard, 0, schedY, frontZ+0.014, schedW, schedH, 0.008)
	// Blue header strip on the schedule card.
	mmdrAddBox(p.body, 0, schedY+schedH*0.33, frontZ+0.019, schedW-0.016, 0.026, 0.004)
	// Upper service header nameplate just under the front eave.
	mmdrAddBox(p.placard, 0, roofY+0.012, frontZ+0.044, 0.26, 0.036, 0.010)

	// 6. Rear hinged collection door (-Z face) with chrome padlock hasp.
	backZ := -cabD * 0.5
	mmdrAddBox(p.body, 0, legH+cabH*0.44, backZ-0.008, cabW*0.76, cabH*0.68, 0.016)
	mmdrAddCylinder(p.chrome, -cabW*0.38-0.008, legH+0.20, backZ-0.012, 0.009, 0.009, 0.06, mmdrSmallCylSegs, true, true)
	mmdrAddCylinder(p.chrome, -cabW*0.38-0.008, legH+0.52, backZ-0.012, 0.009, 0.009, 0.06, mmdrSmallCylSegs, true, true)
	mmdrAddBox(p.chrome, cabW*0.28, legH+0.38, backZ-0.020, 0.030, 0.072, 0.016)
}

// -----------------------------------------------------------------------------
// Style 3: Retro-Modern Crimson Japanese Twin-Slot Pedestal Postbox
// -----------------------------------------------------------------------------

func mmdrBuildJapanese(opts mmdrOptions, rng *mmdrRNG, p *mmdrParts) {
	colR := rng.rangeF(0.066, 0.074)

	// 1. Central steel column pedestal & bolted base flange (y = 0.00 .. 0.62).
	// Heavy square-chamfered dark cast base flange grounded at y=0.
	mmdrAddChamferBox(p.base, 0, 0.016, 0, 0.34, 0.032, 0.34, 0.035)
	// Four corner chrome anchor bolts on base flange.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mmdrAddCylinder(p.chrome, sx*0.125, 0.032, sz*0.125, 0.010, 0.010, 0.014, 6, false, true)
		}
	}
	// Tapered pedestal boot collar + central steel support column.
	bootProfile := [][2]float64{
		{0.118, 0.032},
		{0.112, 0.065},
		{colR + 0.012, 0.115},
		{colR, 0.135},
	}
	mmdrAddLathe(p.base, 0, 0, bootProfile, mmdrCylSegs)
	mmdrAddCylinder(p.base, 0, 0.130, 0, colR, colR, 0.49, mmdrCylSegs, false, true)
	// Under-box mounting flange collar.
	mmdrAddBox(p.base, 0, 0.615, 0, 0.28, 0.028, 0.26)

	// 2. Crimson rounded-corner upper mail cabinet (y = 0.62 .. 1.38).
	boxW := 0.48
	boxD := 0.42
	boxY0 := 0.62
	boxH := 0.76
	boxTop := boxY0 + boxH // 1.38
	mmdrAddChamferBox(p.body, 0, boxY0+boxH*0.5, 0, boxW, boxH, boxD, 0.032)
	// Lower crimson bumper lip and waist trim groove.
	mmdrAddChamferBox(p.body, 0, boxY0+0.016, 0, boxW+0.016, 0.030, boxD+0.016, 0.034)
	// Side collection door outline on right (+X) with chrome lock.
	mmdrAddBox(p.body, boxW*0.5+0.005, boxY0+boxH*0.44, 0, 0.010, boxH*0.64, boxD*0.66)
	mmdrAddBox(p.chrome, boxW*0.5+0.013, boxY0+boxH*0.44, boxD*0.22, 0.012, 0.056, 0.024)

	// 3. Curved overhang rain lid (y = 1.38 .. 1.48).
	lidW := boxW + 0.052
	lidD := boxD + 0.090
	mmdrAddBox(p.body, 0, boxTop+0.012, 0.018, lidW, 0.024, lidD)
	mmdrAddArchRoof(p.body, 0, boxTop+0.024, 0.018, lidW, lidD, 0.078, mmdrArchSegs, true)

	// 4. Twin hooded mail chutes on the front (+Z face, y ~ 1.21).
	frontZ := boxD * 0.5
	slotY := boxTop - 0.165
	slotW := 0.155
	slotH := 0.056
	slotOffsets := [2]float64{-0.115, 0.115}
	flapRad := opts.OpenAngle * math.Pi / 180.0

	for _, ox := range slotOffsets {
		// Crimson hooded visor overhanging each mail slot.
		mmdrAddBox(p.body, ox, slotY+0.008, frontZ+0.018, slotW+0.034, slotH+0.042, 0.042)
		mmdrAddOrientedBox(p.body, ox, slotY+0.036, frontZ+0.044, slotW+0.042, 0.014, 0.068, 0.30, 0, 0)
		// Side hood cheeks.
		mmdrAddBox(p.body, ox-slotW*0.5-0.014, slotY+0.008, frontZ+0.036, 0.012, slotH+0.034, 0.046)
		mmdrAddBox(p.body, ox+slotW*0.5+0.014, slotY+0.008, frontZ+0.036, 0.012, slotH+0.034, 0.046)

		// Polished stainless/chrome rectangular aperture surround.
		fz := frontZ + 0.040
		t := 0.009
		mmdrAddBox(p.chrome, ox, slotY+slotH*0.5, fz, slotW+t*2, t, 0.010)
		mmdrAddBox(p.chrome, ox, slotY-slotH*0.5, fz, slotW+t*2, t, 0.010)
		mmdrAddBox(p.chrome, ox-slotW*0.5-t*0.5, slotY, fz, t, slotH, 0.010)
		mmdrAddBox(p.chrome, ox+slotW*0.5+t*0.5, slotY, fz, t, slotH, 0.010)

		// Dark recessed interior slot cavity.
		mmdrAddBox(p.dark, ox, slotY, fz-0.006, slotW-0.004, slotH-0.004, 0.012)

		// Hinged chrome mail flap tilting inward by openAngle.
		hingeY := slotY + slotH*0.42
		hingeZ := fz - 0.002
		flapH := slotH * 0.78
		flapCY := hingeY - math.Cos(flapRad)*flapH*0.5
		flapCZ := hingeZ - math.Sin(flapRad)*flapH*0.5
		mmdrAddOrientedBox(p.chrome, ox, flapCY, flapCZ, slotW-0.012, flapH, 0.007, -flapRad, 0, 0)

		// White label placard strip above each slot (domestic vs express).
		mmdrAddBox(p.placard, ox, slotY+0.068, frontZ+0.008, slotW+0.014, 0.026, 0.010)
	}

	// 5. Iconic Japanese postal emblem relief (double-bar T motif) & collection schedule window.
	emblemY := boxY0 + 0.43
	mmdrAddBox(p.placard, 0, emblemY+0.034, frontZ+0.008, 0.105, 0.016, 0.010)
	mmdrAddBox(p.placard, 0, emblemY+0.008, frontZ+0.008, 0.105, 0.016, 0.010)
	mmdrAddBox(p.placard, 0, emblemY-0.026, frontZ+0.008, 0.018, 0.064, 0.010)

	// Centered collection schedule window below emblem.
	winY := boxY0 + 0.19
	winW := 0.23
	winH := 0.21
	mmdrAddBox(p.chrome, 0, winY, frontZ+0.008, winW+0.022, winH+0.022, 0.014)
	mmdrAddBox(p.placard, 0, winY, frontZ+0.014, winW, winH, 0.008)
	// Brass/gold schedule header bar and divider line.
	mmdrAddBox(p.trim, 0, winY+winH*0.34, frontZ+0.019, winW-0.016, 0.022, 0.004)
	mmdrAddBox(p.base, 0, winY-0.010, frontZ+0.019, winW-0.026, 0.005, 0.003)
}

// -----------------------------------------------------------------------------
// Scene Assembly, Scaling, Grounding & GLB Export
// -----------------------------------------------------------------------------

func mmdrBuild(opts mmdrOptions) (*scenemodel.Built, mmdrReport, error) {
	if !mmdrValidStyle(opts.Style) {
		return nil, mmdrReport{}, fmt.Errorf("gen mesh maildrop: invalid style %q", opts.Style)
	}

	rng := mmdrNewRNG(opts.Seed)
	pal := mmdrPaletteForStyle(opts.Style, rng)
	p := mmdrNewParts()

	switch opts.Style {
	case "pillar":
		mmdrBuildPillar(opts, rng, p)
	case "street":
		mmdrBuildStreet(opts, rng, p)
	case "japanese":
		mmdrBuildJapanese(opts, rng, p)
	}

	type mmdrEntry struct {
		sub  *mmdrMesh
		name string
		spec mmdrMatSpec
	}
	entries := []mmdrEntry{
		{sub: p.body, name: "maildrop_body", spec: pal.body},
		{sub: p.base, name: "maildrop_base", spec: pal.base},
		{sub: p.trim, name: "maildrop_trim", spec: pal.trim},
		{sub: p.placard, name: "maildrop_placard", spec: pal.placard},
		{sub: p.chrome, name: "maildrop_chrome", spec: pal.chrome},
		{sub: p.dark, name: "maildrop_dark", spec: pal.dark},
	}

	// Compute raw bounds to ground cleanly on y=0 and apply optional axis dimensions.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, e := range entries {
		for _, v := range e.sub.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}
	if math.IsInf(rawMin[1], 1) {
		rawMin = [3]float64{}
		rawMax = [3]float64{}
	}

	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && rawW > 1e-6 {
		sx = opts.Width / rawW
	}
	if opts.Height > 0 && rawH > 1e-6 {
		sy = opts.Height / rawH
	}
	if opts.Depth > 0 && rawD > 1e-6 {
		sz = opts.Depth / rawD
	}

	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz
	yOff := rawMin[1]

	for _, e := range entries {
		for i := range e.sub.positions {
			v := e.sub.positions[i]
			e.sub.positions[i] = math3d.Vec3{
				X: float32(float64(v.X) * sx),
				Y: float32((float64(v.Y) - yOff) * sy),
				Z: float32(float64(v.Z) * sz),
			}
			if nonUniform {
				n := e.sub.normals[i]
				e.sub.normals[i] = mmdrNormalize(float64(n.X)*invSX, float64(n.Y)*invSY, float64(n.Z)*invSZ)
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: e.name,
			BaseColor: math3d.Vec4{
				X: e.spec.color[0],
				Y: e.spec.color[1],
				Z: e.spec.color[2],
				W: 1,
			},
			Roughness: e.spec.roughness,
			Metallic:  e.spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("maildrop")
	if err := root.AddChild(node); err != nil {
		return nil, mmdrReport{}, fmt.Errorf("gen mesh maildrop: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"maildrop": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "maildrop",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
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

	cleanMin := mmdrCleanVec3(bMin)
	cleanMax := mmdrCleanVec3(bMax)
	rep := mmdrReport{
		Style:     opts.Style,
		Width:     mmdrRound5(cleanMax[0] - cleanMin[0]),
		Depth:     mmdrRound5(cleanMax[2] - cleanMin[2]),
		Height:    mmdrRound5(cleanMax[1] - cleanMin[1]),
		OpenAngle: opts.OpenAngle,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: cleanMin,
		BoundsMax: cleanMax,
	}
	return built, rep, nil
}

func mmdrRound5(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e5) / 1e5
}

func mmdrCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		v[i] = mmdrRound5(v[i])
	}
	return v
}

func mmdrWriteGLB(outPath string, opts mmdrOptions) (mmdrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmdrReport{}, errors.New("gen mesh maildrop: output path is required")
	}

	built, rep, err := mmdrBuild(opts)
	if err != nil {
		return mmdrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmdrReport{}, fmt.Errorf("gen mesh maildrop: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmdrReport{}, fmt.Errorf("gen mesh maildrop: mkdir: %w", err)
	}
	if err := mmdrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmdrReport{}, fmt.Errorf("gen mesh maildrop: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mmdrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmaildrop-*.tmp")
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
