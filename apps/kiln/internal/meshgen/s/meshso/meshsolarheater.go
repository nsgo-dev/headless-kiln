package meshso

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
	mslhtStyleTubes     = "tubes"
	mslhtStyleFlatplate = "flatplate"
	mslhtStyleTrough    = "trough"

	mslhtMatGalvanized = "galvanized"
	mslhtMatWhite      = "white"
	mslhtMatStainless  = "stainless"
	mslhtMatWeathered  = "weathered"
	mslhtMatIndustrial = "industrial"

	mslhtDefaultStyle    = mslhtStyleTubes
	mslhtDefaultMaterial = mslhtMatGalvanized
	mslhtDefaultTilt     = 35.0
	mslhtDefaultTubes    = 18
	mslhtDefaultSeed     = int64(1)

	mslhtMinWidth  = 0.8
	mslhtMaxWidth  = 12.0
	mslhtMinDepth  = 0.8
	mslhtMaxDepth  = 8.0
	mslhtMinHeight = 0.8
	mslhtMaxHeight = 6.0
	mslhtMinTilt   = 10.0
	mslhtMaxTilt   = 65.0
	mslhtMinTubes  = 6
	mslhtMaxTubes  = 36
)

var MeshsolarheaterCommand = &clikit.Command{
	Name:    "meshsolarheater",
	Summary: "Generate procedural rooftop solar water heater and thermal collector GLBs (tubes, flatplate, trough)",
	Define:  mslhtDefine,
}

type mslhtOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Tilt     float64
	Tubes    int
	Seed     int64
}

type mslhtReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Tilt      float64    `json:"tilt"`
	Tubes     int        `json:"tubes"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mslhtResult struct {
	clikit.Result
	mslhtReport
}

func mslhtValidStyle(s string) bool {
	switch s {
	case mslhtStyleTubes, mslhtStyleFlatplate, mslhtStyleTrough:
		return true
	default:
		return false
	}
}

func mslhtValidMaterial(m string) bool {
	switch m {
	case mslhtMatGalvanized, mslhtMatWhite, mslhtMatStainless, mslhtMatWeathered, mslhtMatIndustrial:
		return true
	default:
		return false
	}
}

func mslhtStyleDefaults(style string) (w, d, h float64) {
	switch style {
	case mslhtStyleFlatplate:
		return 2.1, 1.9, 1.65
	case mslhtStyleTrough:
		return 3.2, 2.4, 1.95
	default:
		return 2.2, 2.0, 1.75
	}
}

func mslhtValidDim(v, lo, hi float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	return v == 0 || (v >= lo && v <= hi)
}

func mslhtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		tilt     float64
		tubes    int
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mslhtDefaultStyle, "solar heater `style`: tubes, flatplate, or trough")
	fs.StringVar(&material, "material", mslhtDefaultMaterial, "surface `preset`: galvanized, white, stainless, weathered, or industrial")
	fs.Float64Var(&width, "width", 0, "overall collector `width` along X in meters (0 = style default; 0.8..12.0)")
	fs.Float64Var(&depth, "depth", 0, "overall footprint `depth` along Z in meters (0 = style default; 0.8..8.0)")
	fs.Float64Var(&height, "height", 0, "overall peak `height` along Y in meters (0 = style default; 0.8..6.0)")
	fs.Float64Var(&tilt, "tilt", mslhtDefaultTilt, "collector `tilt` angle in degrees (10.0..65.0)")
	fs.IntVar(&tubes, "tubes", mslhtDefaultTubes, "evacuated glass `tube` or riser count (6..36)")
	fs.Int64Var(&seed, "seed", mslhtDefaultSeed, "deterministic PRNG `seed` for valve, bolt, and plumbing variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh solarheater takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh solarheater needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mslhtValidStyle(styleNorm) {
			return clikit.Usagef("-style must be tubes, flatplate, or trough, got %q", style)
		}
		matNorm := strings.ToLower(strings.TrimSpace(material))
		if !mslhtValidMaterial(matNorm) {
			return clikit.Usagef("-material must be galvanized, white, stainless, weathered, or industrial, got %q", material)
		}
		if !mslhtValidDim(width, mslhtMinWidth, mslhtMaxWidth) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mslhtMinWidth, mslhtMaxWidth, width)
		}
		if !mslhtValidDim(depth, mslhtMinDepth, mslhtMaxDepth) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mslhtMinDepth, mslhtMaxDepth, depth)
		}
		if !mslhtValidDim(height, mslhtMinHeight, mslhtMaxHeight) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mslhtMinHeight, mslhtMaxHeight, height)
		}
		if math.IsNaN(tilt) || math.IsInf(tilt, 0) || tilt < mslhtMinTilt || tilt > mslhtMaxTilt {
			return clikit.Usagef("-tilt must be finite and in [%.1f, %.1f], got %v", mslhtMinTilt, mslhtMaxTilt, tilt)
		}
		if tubes < mslhtMinTubes || tubes > mslhtMaxTubes {
			return clikit.Usagef("-tubes must be in [%d, %d], got %d", mslhtMinTubes, mslhtMaxTubes, tubes)
		}

		defW, defD, defH := mslhtStyleDefaults(styleNorm)
		if width == 0 {
			width = defW
		}
		if depth == 0 {
			depth = defD
		}
		if height == 0 {
			height = defH
		}

		opts := mslhtOptions{
			Style:    styleNorm,
			Material: matNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Tilt:     tilt,
			Tubes:    tubes,
			Seed:     seed,
		}

		rep, err := mslhtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mslhtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsolarheater"},
			mslhtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2f, tilt=%.1f, tubes=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Tilt, rep.Tubes, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mslhtRNG struct {
	state uint64
}

func mslhtNewRNG(seed int64) *mslhtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mslhtRNG{state: s}
}

func (r *mslhtRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mslhtRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mslhtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mslhtTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mslhtIdentity() mslhtTransform {
	return mslhtTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mslhtTranslate(x, y, z float64) mslhtTransform {
	t := mslhtIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mslhtRotX(rad float64) mslhtTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mslhtTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mslhtRotY(rad float64) mslhtTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mslhtTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mslhtRotZ(rad float64) mslhtTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mslhtTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mslhtTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mslhtTransform) pt(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mslhtTransform) mul(b mslhtTransform) mslhtTransform {
	return mslhtTransform{
		pos:   t.pt(b.pos[0], b.pos[1], b.pos[2]),
		right: t.vec(b.right[0], b.right[1], b.right[2]),
		up:    t.vec(b.up[0], b.up[1], b.up[2]),
		fwd:   t.vec(b.fwd[0], b.fwd[1], b.fwd[2]),
	}
}

func mslhtSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mslhtAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mslhtScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mslhtCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mslhtLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mslhtNorm3(a [3]float64) [3]float64 {
	l := mslhtLen3(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mslhtBasisFromAxis(axis [3]float64) (u, v, w [3]float64) {
	w = mslhtNorm3(axis)
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u = mslhtNorm3(mslhtCross3(ref, w))
	v = mslhtNorm3(mslhtCross3(w, u))
	return u, v, w
}

// -----------------------------------------------------------------------------
// Submesh builder and procedural primitives
// -----------------------------------------------------------------------------

type mslhtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mslhtSubmesh) addVert(p, n [3]float64, u, v float64) uint32 {
	nn := mslhtNorm3(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mslhtSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mslhtSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mslhtSubmesh) addBox(t mslhtTransform, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	type faceSpec struct {
		pts [4][3]float64
		n   [3]float64
		u   float64
		v   float64
	}
	faces := [6]faceSpec{
		// +Z front
		{pts: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, n: [3]float64{0, 0, 1}, u: sx, v: sy},
		// -Z back
		{pts: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, n: [3]float64{0, 0, -1}, u: sx, v: sy},
		// +X right
		{pts: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, n: [3]float64{1, 0, 0}, u: sz, v: sy},
		// -X left
		{pts: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, n: [3]float64{-1, 0, 0}, u: sz, v: sy},
		// +Y top
		{pts: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, n: [3]float64{0, 1, 0}, u: sx, v: sz},
		// -Y bottom
		{pts: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, n: [3]float64{0, -1, 0}, u: sx, v: sz},
	}
	for _, f := range faces {
		wn := t.vec(f.n[0], f.n[1], f.n[2])
		i0 := m.addVert(t.pt(f.pts[0][0], f.pts[0][1], f.pts[0][2]), wn, 0, 0)
		i1 := m.addVert(t.pt(f.pts[1][0], f.pts[1][1], f.pts[1][2]), wn, f.u, 0)
		i2 := m.addVert(t.pt(f.pts[2][0], f.pts[2][1], f.pts[2][2]), wn, f.u, f.v)
		i3 := m.addVert(t.pt(f.pts[3][0], f.pts[3][1], f.pts[3][2]), wn, 0, f.v)
		m.addQuad(i0, i1, i2, i3)
	}
}

func (m *mslhtSubmesh) addStrut(a, b [3]float64, wx, wy float64) {
	dir := mslhtSub3(b, a)
	length := mslhtLen3(dir)
	if length < 1e-5 {
		return
	}
	u, v, w := mslhtBasisFromAxis(dir)
	mid := mslhtScale3(mslhtAdd3(a, b), 0.5)
	t := mslhtTransform{pos: mid, right: u, up: v, fwd: w}
	m.addBox(t, wx, wy, length)
}

func (m *mslhtSubmesh) addCylinder(a, b [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := mslhtSub3(b, a)
	length := mslhtLen3(dir)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	u, v, w := mslhtBasisFromAxis(dir)
	dr := r0 - r1

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mslhtAdd3(mslhtScale3(u, ca), mslhtScale3(v, sa))
		n := mslhtNorm3(mslhtAdd3(mslhtScale3(radial, length), mslhtScale3(w, dr)))
		p0 := mslhtAdd3(a, mslhtScale3(radial, r0))
		p1 := mslhtAdd3(b, mslhtScale3(radial, r1))
		uf := float64(i) / float64(segs)
		ring0[i] = m.addVert(p0, n, uf, 0)
		ring1[i] = m.addVert(p1, n, uf, length)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mslhtScale3(w, -1)
		cIdx := m.addVert(a, n0, 0.5, 0.5)
		cRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mslhtAdd3(mslhtScale3(u, ca), mslhtScale3(v, sa))
			p := mslhtAdd3(a, mslhtScale3(radial, r0))
			cRing[i] = m.addVert(p, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, cRing[(i+1)%segs], cRing[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := m.addVert(b, w, 0.5, 0.5)
		cRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mslhtAdd3(mslhtScale3(u, ca), mslhtScale3(v, sa))
			p := mslhtAdd3(b, mslhtScale3(radial, r1))
			cRing[i] = m.addVert(p, w, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, cRing[i], cRing[(i+1)%segs])
		}
	}
}

func (m *mslhtSubmesh) addDomeCap(base, axis [3]float64, r, domeH float64, segs, rings int) {
	if r <= 1e-6 || domeH <= 1e-6 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	if rings < 3 {
		rings = 3
	}
	u, v, w := mslhtBasisFromAxis(axis)
	grid := make([][]uint32, rings+1)
	for j := 0; j <= rings; j++ {
		phi := (math.Pi * 0.5) * float64(j) / float64(rings)
		cp, sp := math.Cos(phi), math.Sin(phi)
		ringR := r * cp
		ringH := domeH * sp
		grid[j] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mslhtAdd3(mslhtScale3(u, ca), mslhtScale3(v, sa))
			p := mslhtAdd3(base, mslhtAdd3(mslhtScale3(radial, ringR), mslhtScale3(w, ringH)))
			n := mslhtNorm3(mslhtAdd3(mslhtScale3(radial, cp/r), mslhtScale3(w, sp/domeH)))
			grid[j][i] = m.addVert(p, n, float64(i)/float64(segs), float64(j)/float64(rings))
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			m.addQuad(grid[j][i], grid[j][i+1], grid[j+1][i+1], grid[j+1][i])
		}
	}
}

func (m *mslhtSubmesh) addRing(center, axis [3]float64, rOuter, rInner, length float64, segs int) {
	if rOuter <= rInner+1e-6 || length <= 1e-6 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	u, v, w := mslhtBasisFromAxis(axis)
	half := length * 0.5
	a := mslhtAdd3(center, mslhtScale3(w, -half))
	b := mslhtAdd3(center, mslhtScale3(w, half))

	// Outer & inner cylindrical walls.
	o0 := make([]uint32, segs+1)
	o1 := make([]uint32, segs+1)
	in0 := make([]uint32, segs+1)
	in1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mslhtAdd3(mslhtScale3(u, ca), mslhtScale3(v, sa))
		uf := float64(i) / float64(segs)
		o0[i] = m.addVert(mslhtAdd3(a, mslhtScale3(rad, rOuter)), rad, uf, 0)
		o1[i] = m.addVert(mslhtAdd3(b, mslhtScale3(rad, rOuter)), rad, uf, length)
		inN := mslhtScale3(rad, -1)
		in0[i] = m.addVert(mslhtAdd3(a, mslhtScale3(rad, rInner)), inN, uf, 0)
		in1[i] = m.addVert(mslhtAdd3(b, mslhtScale3(rad, rInner)), inN, uf, length)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(o0[i], o0[i+1], o1[i+1], o1[i])
		m.addQuad(in0[i+1], in0[i], in1[i], in1[i+1])
	}

	// Annular end faces.
	nA := mslhtScale3(w, -1)
	ao0 := make([]uint32, segs+1)
	ai0 := make([]uint32, segs+1)
	bo1 := make([]uint32, segs+1)
	bi1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mslhtAdd3(mslhtScale3(u, ca), mslhtScale3(v, sa))
		uf := float64(i) / float64(segs)
		ao0[i] = m.addVert(mslhtAdd3(a, mslhtScale3(rad, rOuter)), nA, uf, 1)
		ai0[i] = m.addVert(mslhtAdd3(a, mslhtScale3(rad, rInner)), nA, uf, 0)
		bo1[i] = m.addVert(mslhtAdd3(b, mslhtScale3(rad, rOuter)), w, uf, 1)
		bi1[i] = m.addVert(mslhtAdd3(b, mslhtScale3(rad, rInner)), w, uf, 0)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ao0[i+1], ao0[i], ai0[i], ai0[i+1])
		m.addQuad(bo1[i], bo1[i+1], bi1[i+1], bi1[i])
	}
}

func (m *mslhtSubmesh) addPipePath(pts [][3]float64, r float64, segs int) {
	if len(pts) < 2 || r <= 1e-6 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		m.addCylinder(pts[i], pts[i+1], r, r, segs, i == 0, i == len(pts)-2)
	}
	// Smooth spherical elbow caps at interior joints so bends are watertight.
	for i := 1; i < len(pts)-1; i++ {
		m.addSphere(pts[i], r*1.08, segs, 4)
	}
}

func (m *mslhtSubmesh) addSphere(center [3]float64, r float64, segs, rings int) {
	if r <= 1e-6 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	if rings < 4 {
		rings = 4
	}
	grid := make([][]uint32, rings+1)
	for j := 0; j <= rings; j++ {
		phi := -math.Pi*0.5 + math.Pi*float64(j)/float64(rings)
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[j] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := 2 * math.Pi * float64(i) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			n := [3]float64{cp * ct, sp, cp * st}
			p := mslhtAdd3(center, mslhtScale3(n, r))
			grid[j][i] = m.addVert(p, n, float64(i)/float64(segs), float64(j)/float64(rings))
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			m.addQuad(grid[j][i], grid[j+1][i], grid[j+1][i+1], grid[j][i+1])
		}
	}
}

// -----------------------------------------------------------------------------
// Material buckets & presets
// -----------------------------------------------------------------------------

type mslhtBuckets struct {
	frame    *mslhtSubmesh
	tank     *mslhtSubmesh
	endcap   *mslhtSubmesh
	glass    *mslhtSubmesh
	absorber *mslhtSubmesh
	mirror   *mslhtSubmesh
	copper   *mslhtSubmesh
	brass    *mslhtSubmesh
	accent   *mslhtSubmesh
}

func mslhtNewBuckets() *mslhtBuckets {
	return &mslhtBuckets{
		frame:    &mslhtSubmesh{},
		tank:     &mslhtSubmesh{},
		endcap:   &mslhtSubmesh{},
		glass:    &mslhtSubmesh{},
		absorber: &mslhtSubmesh{},
		mirror:   &mslhtSubmesh{},
		copper:   &mslhtSubmesh{},
		brass:    &mslhtSubmesh{},
		accent:   &mslhtSubmesh{},
	}
}

func (b *mslhtBuckets) all() []*mslhtSubmesh {
	return []*mslhtSubmesh{
		b.frame, b.tank, b.endcap, b.glass, b.absorber, b.mirror, b.copper, b.brass, b.accent,
	}
}

type mslhtPalette struct {
	frame    [3]float32
	frameR   float32
	frameM   float32
	tank     [3]float32
	tankR    float32
	tankM    float32
	endcap   [3]float32
	endcapR  float32
	endcapM  float32
	glass    [3]float32
	glassR   float32
	glassM   float32
	absorber [3]float32
	absorbR  float32
	absorbM  float32
	mirror   [3]float32
	mirrorR  float32
	mirrorM  float32
	copper   [3]float32
	copperR  float32
	copperM  float32
	brass    [3]float32
	brassR   float32
	brassM   float32
	accent   [3]float32
	accentR  float32
	accentM  float32
}

func mslhtMaterialPalette(preset string) mslhtPalette {
	p := mslhtPalette{
		frame:    [3]float32{0.62, 0.65, 0.68},
		frameR:   0.38,
		frameM:   0.82,
		tank:     [3]float32{0.84, 0.86, 0.88},
		tankR:    0.28,
		tankM:    0.42,
		endcap:   [3]float32{0.18, 0.21, 0.25},
		endcapR:  0.62,
		endcapM:  0.08,
		glass:    [3]float32{0.05, 0.13, 0.30},
		glassR:   0.08,
		glassM:   0.18,
		absorber: [3]float32{0.04, 0.06, 0.12},
		absorbR:  0.34,
		absorbM:  0.48,
		mirror:   [3]float32{0.86, 0.89, 0.92},
		mirrorR:  0.07,
		mirrorM:  0.96,
		copper:   [3]float32{0.76, 0.42, 0.24},
		copperR:  0.26,
		copperM:  0.92,
		brass:    [3]float32{0.78, 0.62, 0.26},
		brassR:   0.28,
		brassM:   0.90,
		accent:   [3]float32{0.76, 0.14, 0.12},
		accentR:  0.44,
		accentM:  0.08,
	}

	switch preset {
	case mslhtMatWhite:
		p.frame = [3]float32{0.82, 0.84, 0.86}
		p.frameR = 0.34
		p.frameM = 0.22
		p.tank = [3]float32{0.93, 0.94, 0.95}
		p.tankR = 0.22
		p.tankM = 0.08
		p.endcap = [3]float32{0.24, 0.32, 0.44}
		p.endcapR = 0.48
		p.glass = [3]float32{0.06, 0.16, 0.36}
	case mslhtMatStainless:
		p.frame = [3]float32{0.72, 0.75, 0.78}
		p.frameR = 0.26
		p.frameM = 0.92
		p.tank = [3]float32{0.80, 0.83, 0.86}
		p.tankR = 0.20
		p.tankM = 0.94
		p.endcap = [3]float32{0.14, 0.15, 0.17}
		p.glass = [3]float32{0.04, 0.11, 0.28}
	case mslhtMatWeathered:
		p.frame = [3]float32{0.46, 0.47, 0.45}
		p.frameR = 0.64
		p.frameM = 0.56
		p.tank = [3]float32{0.72, 0.70, 0.65}
		p.tankR = 0.58
		p.tankM = 0.24
		p.endcap = [3]float32{0.22, 0.21, 0.20}
		p.endcapR = 0.78
		p.glass = [3]float32{0.09, 0.16, 0.28}
		p.glassR = 0.22
		p.copper = [3]float32{0.46, 0.52, 0.42}
		p.copperR = 0.54
		p.copperM = 0.62
		p.brass = [3]float32{0.58, 0.50, 0.32}
		p.brassR = 0.48
		p.brassM = 0.70
	case mslhtMatIndustrial:
		p.frame = [3]float32{0.22, 0.25, 0.28}
		p.frameR = 0.46
		p.frameM = 0.74
		p.tank = [3]float32{0.68, 0.71, 0.74}
		p.tankR = 0.30
		p.tankM = 0.84
		p.endcap = [3]float32{0.14, 0.16, 0.18}
		p.accent = [3]float32{0.90, 0.48, 0.08}
		p.accentR = 0.36
	}
	return p
}

// -----------------------------------------------------------------------------
// Shared sub-assemblies (footplates, tank, valves, copper plumbing)
// -----------------------------------------------------------------------------

func mslhtAddFootplate(b *mslhtBuckets, x, z, plateW, plateD, plateH float64) {
	b.frame.addBox(mslhtTranslate(x, plateH*0.5, z), plateW, plateH, plateD)
	boltR := math.Min(plateW, plateD) * 0.09
	boltH := plateH * 1.15
	dx := plateW * 0.33
	dz := plateD * 0.33
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := x + sx*dx
			bz := z + sz*dz
			b.accent.addCylinder([3]float64{bx, plateH, bz}, [3]float64{bx, plateH + boltH, bz}, boltR, boltR, 6, false, true)
		}
	}
}

func mslhtAddHorizontalTank(b *mslhtBuckets, tankLen, tankR, yTank, zTank float64, rng *mslhtRNG) {
	halfLen := tankLen * 0.5
	left := [3]float64{-halfLen, yTank, zTank}
	right := [3]float64{halfLen, yTank, zTank}

	// Main insulated cylindrical tank body.
	b.tank.addCylinder(left, right, tankR, tankR, 28, false, false)

	// Domed end caps and seam flanges.
	domeH := tankR * 0.38
	b.endcap.addDomeCap(left, [3]float64{-1, 0, 0}, tankR*1.01, domeH, 28, 6)
	b.endcap.addDomeCap(right, [3]float64{1, 0, 0}, tankR*1.01, domeH, 28, 6)
	b.frame.addRing(left, [3]float64{1, 0, 0}, tankR*1.03, tankR*0.97, 0.028, 28)
	b.frame.addRing(right, [3]float64{1, 0, 0}, tankR*1.03, tankR*0.97, 0.028, 28)

	// Mid-body thermal jacket seam ring.
	b.frame.addRing([3]float64{0, yTank, zTank}, [3]float64{1, 0, 0}, tankR*1.015, tankR*0.99, 0.018, 28)

	// Top Pressure Relief Valve (T&P) assembly on right-of-center top port.
	prvX := halfLen * 0.45
	prvBase := [3]float64{prvX, yTank + tankR*0.96, zTank}
	prvTop := [3]float64{prvX, yTank + tankR + 0.14, zTank}
	b.endcap.addCylinder(
		[3]float64{prvX, yTank + tankR*0.92, zTank},
		[3]float64{prvX, yTank + tankR + 0.025, zTank},
		0.036, 0.032, 12, false, true,
	)
	b.brass.addCylinder(prvBase, [3]float64{prvX, yTank + tankR + 0.055, zTank}, 0.024, 0.024, 6, false, true)
	b.brass.addCylinder([3]float64{prvX, yTank + tankR + 0.055, zTank}, prvTop, 0.020, 0.018, 12, false, true)
	// Relief lever handle.
	leverAngle := rng.rangeF(-0.25, 0.25)
	leverT := mslhtTranslate(prvX+0.028, yTank+tankR+0.135, zTank).mul(mslhtRotY(leverAngle))
	b.accent.addBox(leverT, 0.068, 0.014, 0.018)
	// Small angled copper blow-off tail pipe from T&P valve.
	b.copper.addPipePath([][3]float64{
		{prvX, yTank + tankR + 0.09, zTank},
		{prvX + 0.09, yTank + tankR + 0.09, zTank - 0.05},
		{prvX + 0.09, yTank + tankR - 0.08, zTank - 0.09},
	}, 0.011, 10)

	// Left-of-center air vent / sacrificial anode port cap.
	ventX := -halfLen * 0.48
	b.endcap.addCylinder(
		[3]float64{ventX, yTank + tankR*0.92, zTank},
		[3]float64{ventX, yTank + tankR + 0.03, zTank},
		0.032, 0.028, 12, false, true,
	)
	b.brass.addCylinder(
		[3]float64{ventX, yTank + tankR + 0.025, zTank},
		[3]float64{ventX, yTank + tankR + 0.095, zTank},
		0.018, 0.015, 10, false, true,
	)
	b.accent.addCylinder(
		[3]float64{ventX, yTank + tankR + 0.092, zTank},
		[3]float64{ventX, yTank + tankR + 0.115, zTank},
		0.021, 0.016, 10, true, true,
	)
}

func mslhtAddTankPlumbing(b *mslhtBuckets, halfTankLen, tankR, yTank, zTank, zRearLeg, footY float64, rng *mslhtRNG) {
	pipeR := 0.016
	// Hot-water outlet copper manifold on the right end dropping down along the rear leg.
	outX := halfTankLen + tankR*0.32
	dropX := halfTankLen * 0.92
	dropZ := zRearLeg - 0.06
	b.brass.addCylinder(
		[3]float64{halfTankLen + tankR*0.20, yTank - tankR*0.18, zTank},
		[3]float64{outX + 0.04, yTank - tankR*0.18, zTank},
		0.026, 0.026, 6, true, true,
	)
	b.copper.addPipePath([][3]float64{
		{halfTankLen + tankR*0.15, yTank - tankR*0.18, zTank},
		{outX + 0.10, yTank - tankR*0.18, zTank},
		{outX + 0.10, yTank - tankR*0.18, dropZ},
		{dropX + 0.08, yTank - tankR*0.18, dropZ},
		{dropX + 0.08, footY + 0.12, dropZ},
		{dropX + 0.08, footY + 0.02, dropZ},
	}, pipeR, 10)
	// Inline brass shut-off valve + red T-handle on hot drop.
	valY := yTank * 0.56
	b.brass.addCylinder([3]float64{dropX + 0.08, valY - 0.045, dropZ}, [3]float64{dropX + 0.08, valY + 0.045, dropZ}, 0.028, 0.028, 8, true, true)
	handleYaw := rng.rangeF(-0.2, 0.2)
	b.accent.addBox(mslhtTranslate(dropX+0.125, valY, dropZ).mul(mslhtRotZ(handleYaw)), 0.075, 0.018, 0.016)
	// Roof pipe collar.
	b.endcap.addCylinder([3]float64{dropX + 0.08, footY, dropZ}, [3]float64{dropX + 0.08, footY + 0.035, dropZ}, 0.045, 0.036, 12, true, true)

	// Cold-water inlet copper manifold on the left end with pressure gauge & valve.
	inX := -(halfTankLen + tankR*0.32)
	cDropX := -halfTankLen * 0.92
	b.brass.addCylinder(
		[3]float64{-(halfTankLen + tankR*0.20), yTank - tankR*0.28, zTank},
		[3]float64{inX - 0.04, yTank - tankR*0.28, zTank},
		0.026, 0.026, 6, true, true,
	)
	b.copper.addPipePath([][3]float64{
		{-(halfTankLen + tankR*0.15), yTank - tankR*0.28, zTank},
		{inX - 0.10, yTank - tankR*0.28, zTank},
		{inX - 0.10, yTank - tankR*0.28, dropZ},
		{cDropX - 0.08, yTank - tankR*0.28, dropZ},
		{cDropX - 0.08, footY + 0.12, dropZ},
		{cDropX - 0.08, footY + 0.02, dropZ},
	}, pipeR, 10)
	// Pressure gauge dial mounted on cold manifold.
	gaugeY := yTank * 0.62
	b.brass.addCylinder(
		[3]float64{cDropX - 0.08, gaugeY, dropZ},
		[3]float64{cDropX - 0.08, gaugeY, dropZ - 0.045},
		0.014, 0.014, 8, true, true,
	)
	b.brass.addCylinder(
		[3]float64{cDropX - 0.08, gaugeY, dropZ - 0.042},
		[3]float64{cDropX - 0.08, gaugeY, dropZ - 0.068},
		0.038, 0.038, 16, true, true,
	)
	b.glass.addCylinder(
		[3]float64{cDropX - 0.08, gaugeY, dropZ - 0.068},
		[3]float64{cDropX - 0.08, gaugeY, dropZ - 0.072},
		0.032, 0.032, 16, false, true,
	)
	// Roof pipe collar.
	b.endcap.addCylinder([3]float64{cDropX - 0.08, footY, dropZ}, [3]float64{cDropX - 0.08, footY + 0.035, dropZ}, 0.045, 0.036, 12, true, true)
}

func mslhtAddTankCradle(b *mslhtBuckets, x, yTank, zTank, tankR, strutW float64) {
	// Curved saddle cradle & top clamping strap around tank.
	b.frame.addRing([3]float64{x, yTank, zTank}, [3]float64{1, 0, 0}, tankR*1.045, tankR*1.005, strutW*0.95, 24)
	// Lower saddle gusset block under tank.
	b.frame.addBox(mslhtTranslate(x, yTank-tankR-0.025, zTank), strutW*1.3, 0.05, tankR*1.25)
}

// -----------------------------------------------------------------------------
// Style 1: Evacuated Glass-Tube Thermosiphon Solar Heater ("tubes")
// -----------------------------------------------------------------------------

func mslhtBuildTubes(b *mslhtBuckets, opts mslhtOptions, rng *mslhtRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	tiltRad := opts.Tilt * math.Pi / 180.0
	ct, st := math.Cos(tiltRad), math.Sin(tiltRad)

	footH := 0.018
	tankR := math.Max(0.18, math.Min(0.28, H*0.145))
	tankLen := W * 0.90

	// Compute tank and front collector rail coordinates consistent with tilt, depth, height.
	yTank := math.Max(tankR+0.55, H-tankR-0.15)
	yFront := math.Max(0.20, math.Min(0.34, H*0.16))
	dy := yTank - tankR*0.55 - yFront
	dz := dy / math.Max(0.22, math.Tan(tiltRad))
	maxDZ := D * 0.86
	if dz > maxDZ {
		dz = maxDZ
		yFront = yTank - tankR*0.55 - dz*math.Tan(tiltRad)
		if yFront < 0.14 {
			yFront = 0.14
		}
	}
	zTank := -dz * 0.46
	zFront := zTank + dz
	zRearFoot := zTank - tankR*0.55

	// Determine A-frame bay X positions (2 bays, or 3 for wide collectors).
	frameSpan := tankLen * 0.82
	frameXs := []float64{-frameSpan * 0.5, frameSpan * 0.5}
	if W >= 2.8 {
		frameXs = []float64{-frameSpan * 0.5, 0, frameSpan * 0.5}
	}
	strut := math.Max(0.036, math.Min(0.055, W*0.020))

	// Build galvanized A-frame support stand.
	for _, fx := range frameXs {
		mslhtAddFootplate(b, fx, zFront, 0.14, 0.14, footH)
		mslhtAddFootplate(b, fx, zRearFoot, 0.14, 0.14, footH)

		pFrontFoot := [3]float64{fx, footH, zFront}
		pFrontRail := [3]float64{fx, yFront, zFront}
		pRearFoot := [3]float64{fx, footH, zRearFoot}
		pTankSaddle := [3]float64{fx, yTank - tankR - 0.02, zTank}
		pRearTop := [3]float64{fx, yTank - tankR - 0.02, zRearFoot}

		// Front short vertical post & inclined collector rail.
		b.frame.addStrut(pFrontFoot, pFrontRail, strut, strut)
		b.frame.addStrut(pFrontRail, pTankSaddle, strut, strut)
		// Rear vertical leg & top horizontal saddle arm.
		b.frame.addStrut(pRearFoot, pRearTop, strut, strut)
		b.frame.addStrut(pRearTop, pTankSaddle, strut, strut)
		// Lower base tie-bar connecting front and rear footplates.
		b.frame.addStrut([3]float64{fx, footH + strut*0.6, zFront}, [3]float64{fx, footH + strut*0.6, zRearFoot}, strut*0.85, strut*0.85)
		// Mid-frame diagonal triangular brace for side rigidity.
		midSlope := [3]float64{fx, (yFront + pTankSaddle[1]) * 0.52, (zFront + zTank) * 0.52}
		midRear := [3]float64{fx, footH + (pRearTop[1]-footH)*0.36, zRearFoot}
		b.frame.addStrut(midSlope, midRear, strut*0.72, strut*0.72)

		mslhtAddTankCradle(b, fx, yTank, zTank, tankR, strut)
	}

	// Horizontal crossbars & rear diagonal X-braces between adjacent A-frame bays.
	for i := 0; i < len(frameXs)-1; i++ {
		x0, x1 := frameXs[i], frameXs[i+1]
		yBot := footH + 0.10
		yTop := yTank - tankR - 0.08
		// Rear X-braces.
		b.frame.addStrut([3]float64{x0, yBot, zRearFoot}, [3]float64{x1, yTop, zRearFoot}, strut*0.58, strut*0.58)
		b.frame.addStrut([3]float64{x1, yBot, zRearFoot}, [3]float64{x0, yTop, zRearFoot}, strut*0.58, strut*0.58)
		// Rear lower horizontal rail.
		b.frame.addStrut([3]float64{x0, yBot, zRearFoot}, [3]float64{x1, yBot, zRearFoot}, strut*0.75, strut*0.75)
	}

	// Front lower tail-holder C-channel bar & mid-span tube support rail.
	railSpan := tankLen * 0.94
	tailBarT := mslhtTranslate(0, yFront, zFront).mul(mslhtRotX(-tiltRad))
	b.frame.addBox(tailBarT, railSpan, strut*1.35, strut*1.6)
	midY := (yFront + yTank - tankR*0.55) * 0.50
	midZ := (zFront + zTank) * 0.50
	midBarT := mslhtTranslate(0, midY-0.035*ct, midZ-0.035*st).mul(mslhtRotX(-tiltRad))
	b.frame.addBox(midBarT, railSpan, strut*0.8, strut*1.1)

	// Evacuated dark-blue borosilicate glass tube array.
	tubeCount := opts.Tubes
	usableW := tankLen * 0.88
	pitch := usableW / float64(tubeCount)
	tubeR := math.Min(0.032, pitch*0.36)
	innerR := tubeR * 0.72

	// Tube direction vector from bottom tail-cup up into tank manifold.
	pTopRef := [3]float64{0, yTank - tankR*0.48, zTank + tankR*0.42}
	pBotRef := [3]float64{0, yFront + 0.035, zFront - 0.01}
	tubeAxis := mslhtNorm3(mslhtSub3(pTopRef, pBotRef))

	for i := 0; i < tubeCount; i++ {
		tx := -usableW*0.5 + (float64(i)+0.5)*pitch
		pBot := [3]float64{tx, pBotRef[1], pBotRef[2]}
		pTop := [3]float64{tx, pTopRef[1], pTopRef[2]}

		// Outer dark-blue borosilicate glass tube + rounded hemispherical bottom tip.
		b.glass.addCylinder(pBot, pTop, tubeR, tubeR, 12, false, false)
		b.glass.addDomeCap(pBot, mslhtScale3(tubeAxis, -1), tubeR, tubeR*1.05, 12, 4)

		// Inner selective-absorber core visible through tube tips/collar.
		pAbsBot := mslhtAdd3(pBot, mslhtScale3(tubeAxis, tubeR*0.5))
		pAbsTop := mslhtAdd3(pTop, mslhtScale3(tubeAxis, -0.02))
		b.absorber.addCylinder(pAbsBot, pAbsTop, innerR, innerR, 10, true, false)

		// EPDM dust-seal grommet collar where the glass tube enters the storage tank.
		grommetPos := mslhtAdd3(pTop, mslhtScale3(tubeAxis, -0.045))
		b.endcap.addRing(grommetPos, tubeAxis, tubeR*1.32, tubeR*0.95, 0.032, 12)

		// Lower tail-holder plastic/rubber cup on the front rail.
		cupPos := mslhtAdd3(pBot, mslhtScale3(tubeAxis, -0.005))
		b.endcap.addCylinder(
			mslhtAdd3(cupPos, mslhtScale3(tubeAxis, -0.022)),
			mslhtAdd3(cupPos, mslhtScale3(tubeAxis, 0.032)),
			tubeR*1.28, tubeR*1.18, 10, true, false,
		)
	}

	// Horizontal insulated cylindrical hot-water storage tank & copper plumbing.
	mslhtAddHorizontalTank(b, tankLen, tankR, yTank, zTank, rng)
	mslhtAddTankPlumbing(b, tankLen*0.5, tankR, yTank, zTank, zRearFoot, footH, rng)
}

// -----------------------------------------------------------------------------
// Style 2: Flat-Plate Glazed Thermal Collector Panel on A-Frame ("flatplate")
// -----------------------------------------------------------------------------

func mslhtBuildFlatplate(b *mslhtBuckets, opts mslhtOptions, rng *mslhtRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	tiltRad := opts.Tilt * math.Pi / 180.0
	ct, st := math.Cos(tiltRad), math.Sin(tiltRad)

	footH := 0.018
	tankR := math.Max(0.16, math.Min(0.25, H*0.135))
	tankLen := W * 0.88
	panelW := W * 0.94
	panelThick := 0.095

	// Place upper storage tank and inclined flat-plate panel.
	yTank := math.Max(tankR+0.55, H-tankR-0.15)
	yFront := math.Max(0.22, math.Min(0.36, H*0.18))
	panelTopY := yTank - tankR*0.85
	dy := panelTopY - yFront
	dz := dy / math.Max(0.22, math.Tan(tiltRad))
	maxDZ := D * 0.82
	if dz > maxDZ {
		dz = maxDZ
		yFront = panelTopY - dz*math.Tan(tiltRad)
		if yFront < 0.14 {
			yFront = 0.14
		}
	}
	zTank := -dz * 0.45
	zPanelTop := zTank + tankR*0.45
	zFront := zPanelTop + dz
	zRearFoot := zTank - tankR*0.55

	panelLen := math.Hypot(panelTopY-yFront, zFront-zPanelTop)
	panelMidY := (panelTopY + yFront) * 0.5
	panelMidZ := (zPanelTop + zFront) * 0.5

	// Panel local coordinate frame: X = width, Y = outward normal (+Y/+Z), Z = down-slope (+Z/-Y).
	panelT := mslhtTranslate(0, panelMidY, panelMidZ).mul(mslhtRotX(tiltRad))

	// Extruded perimeter collector casing frame (4 border rails + backing pan).
	border := 0.052
	b.frame.addBox(panelT.mul(mslhtTranslate(0, -panelThick*0.42, 0)), panelW, panelThick*0.16, panelLen)
	b.frame.addBox(panelT.mul(mslhtTranslate(-panelW*0.5+border*0.5, 0, 0)), border, panelThick, panelLen)
	b.frame.addBox(panelT.mul(mslhtTranslate(panelW*0.5-border*0.5, 0, 0)), border, panelThick, panelLen)
	b.frame.addBox(panelT.mul(mslhtTranslate(0, 0, -panelLen*0.5+border*0.5)), panelW-border*2, panelThick, border)
	b.frame.addBox(panelT.mul(mslhtTranslate(0, 0, panelLen*0.5-border*0.5)), panelW-border*2, panelThick, border)

	// Molded corner brackets on the 4 panel corners.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.endcap.addBox(panelT.mul(mslhtTranslate(sx*(panelW*0.5-0.03), 0.004, sz*(panelLen*0.5-0.03))), 0.075, panelThick*1.06, 0.075)
		}
	}

	// Internal dark selective-coated absorber plate + vertical copper riser pipes & headers.
	innerW := panelW - border*2.2
	innerL := panelLen - border*2.2
	b.absorber.addBox(panelT.mul(mslhtTranslate(0, -panelThick*0.16, 0)), innerW, 0.012, innerL)

	riserCount := opts.Tubes
	if riserCount > 24 {
		riserCount = 24
	}
	riserPitch := innerW / float64(riserCount)
	riserR := math.Min(0.010, riserPitch*0.18)
	topHeaderZ := -innerL*0.5 + 0.045
	botHeaderZ := innerL*0.5 - 0.045
	for i := 0; i < riserCount; i++ {
		rx := -innerW*0.5 + (float64(i)+0.5)*riserPitch
		a := panelT.pt(rx, -panelThick*0.04, topHeaderZ)
		c := panelT.pt(rx, -panelThick*0.04, botHeaderZ)
		b.copper.addCylinder(a, c, riserR, riserR, 8, false, false)
	}
	// Upper & lower horizontal copper collector headers inside the panel.
	b.copper.addCylinder(
		panelT.pt(-innerW*0.48, -panelThick*0.02, topHeaderZ),
		panelT.pt(innerW*0.48, -panelThick*0.02, topHeaderZ),
		0.016, 0.016, 10, true, true,
	)
	b.copper.addCylinder(
		panelT.pt(-innerW*0.48, -panelThick*0.02, botHeaderZ),
		panelT.pt(innerW*0.48, -panelThick*0.02, botHeaderZ),
		0.016, 0.016, 10, true, true,
	)

	// Tempered solar glazing cover pane seated in dark EPDM gasket lip.
	b.glass.addBox(panelT.mul(mslhtTranslate(0, panelThick*0.36, 0)), innerW+0.012, 0.012, innerL+0.012)
	b.endcap.addBox(panelT.mul(mslhtTranslate(0, panelThick*0.46, -innerL*0.5)), innerW+0.02, 0.012, 0.018)
	b.endcap.addBox(panelT.mul(mslhtTranslate(0, panelThick*0.46, innerL*0.5)), innerW+0.02, 0.012, 0.018)
	b.endcap.addBox(panelT.mul(mslhtTranslate(-innerW*0.5, panelThick*0.46, 0)), 0.018, 0.012, innerL+0.02)
	b.endcap.addBox(panelT.mul(mslhtTranslate(innerW*0.5, panelThick*0.46, 0)), 0.018, 0.012, innerL+0.02)

	// Galvanized A-frame support stand.
	frameSpan := panelW * 0.78
	frameXs := []float64{-frameSpan * 0.5, frameSpan * 0.5}
	if W >= 2.8 {
		frameXs = []float64{-frameSpan * 0.5, 0, frameSpan * 0.5}
	}
	strut := math.Max(0.036, math.Min(0.055, W*0.020))

	for _, fx := range frameXs {
		mslhtAddFootplate(b, fx, zFront, 0.14, 0.14, footH)
		mslhtAddFootplate(b, fx, zRearFoot, 0.14, 0.14, footH)

		pFrontFoot := [3]float64{fx, footH, zFront}
		pFrontRail := [3]float64{fx, yFront - panelThick*0.45*ct, zFront - panelThick*0.45*st}
		pRearFoot := [3]float64{fx, footH, zRearFoot}
		pTankSaddle := [3]float64{fx, yTank - tankR - 0.02, zTank}
		pRearTop := [3]float64{fx, yTank - tankR - 0.02, zRearFoot}

		b.frame.addStrut(pFrontFoot, pFrontRail, strut, strut)
		b.frame.addStrut(pFrontRail, pTankSaddle, strut, strut)
		b.frame.addStrut(pRearFoot, pRearTop, strut, strut)
		b.frame.addStrut(pRearTop, pTankSaddle, strut, strut)
		b.frame.addStrut([3]float64{fx, footH + strut*0.6, zFront}, [3]float64{fx, footH + strut*0.6, zRearFoot}, strut*0.85, strut*0.85)
		midPanel := [3]float64{fx, (pFrontRail[1] + pTankSaddle[1]) * 0.52, (pFrontRail[2] + zTank) * 0.52}
		midRear := [3]float64{fx, footH + (pRearTop[1]-footH)*0.38, zRearFoot}
		b.frame.addStrut(midPanel, midRear, strut*0.72, strut*0.72)

		mslhtAddTankCradle(b, fx, yTank, zTank, tankR, strut)
	}

	// Horizontal purlins & rear X-braces.
	for i := 0; i < len(frameXs)-1; i++ {
		x0, x1 := frameXs[i], frameXs[i+1]
		yBot := footH + 0.10
		yTop := yTank - tankR - 0.08
		b.frame.addStrut([3]float64{x0, yBot, zRearFoot}, [3]float64{x1, yTop, zRearFoot}, strut*0.58, strut*0.58)
		b.frame.addStrut([3]float64{x1, yBot, zRearFoot}, [3]float64{x0, yTop, zRearFoot}, strut*0.58, strut*0.58)
		b.frame.addStrut([3]float64{x0, yBot, zRearFoot}, [3]float64{x1, yBot, zRearFoot}, strut*0.75, strut*0.75)
	}
	// Two under-panel purlin crossbars.
	for _, zOff := range []float64{-panelLen * 0.30, panelLen * 0.30} {
		b.frame.addBox(panelT.mul(mslhtTranslate(0, -panelThick*0.55-strut*0.4, zOff)), frameSpan+0.12, strut*0.85, strut*1.05)
	}

	// Horizontal insulated cylindrical tank & copper thermosiphon loop connecting panel to tank.
	mslhtAddHorizontalTank(b, tankLen, tankR, yTank, zTank, rng)
	mslhtAddTankPlumbing(b, tankLen*0.5, tankR, yTank, zTank, zRearFoot, footH, rng)

	// External copper thermosiphon riser/return pipes connecting upper/lower panel headers to tank.
	pTopRight := panelT.pt(panelW*0.5, 0, -panelLen*0.42)
	b.copper.addPipePath([][3]float64{
		pTopRight,
		{panelW*0.5 + 0.07, pTopRight[1], pTopRight[2]},
		{panelW*0.5 + 0.07, yTank + tankR*0.18, zTank + tankR*0.25},
		{tankLen * 0.5, yTank + tankR*0.18, zTank + tankR*0.25},
	}, 0.015, 10)
	b.brass.addCylinder(
		[3]float64{panelW*0.5 - 0.01, pTopRight[1], pTopRight[2]},
		[3]float64{panelW*0.5 + 0.04, pTopRight[1], pTopRight[2]},
		0.023, 0.023, 6, true, true,
	)

	pBotLeft := panelT.pt(-panelW*0.5, 0, panelLen*0.42)
	b.copper.addPipePath([][3]float64{
		pBotLeft,
		{-panelW*0.5 - 0.07, pBotLeft[1], pBotLeft[2]},
		{-panelW*0.5 - 0.07, yTank - tankR*0.52, zTank + tankR*0.30},
		{-tankLen * 0.5, yTank - tankR*0.52, zTank + tankR*0.30},
	}, 0.015, 10)
	b.brass.addCylinder(
		[3]float64{-panelW*0.5 + 0.01, pBotLeft[1], pBotLeft[2]},
		[3]float64{-panelW*0.5 - 0.04, pBotLeft[1], pBotLeft[2]},
		0.023, 0.023, 6, true, true,
	)
}

// -----------------------------------------------------------------------------
// Style 3: Industrial Parabolic-Trough Solar Concentrator Unit ("trough")
// -----------------------------------------------------------------------------

func mslhtAddParabolicShell(b *mslhtBuckets, t mslhtTransform, length, aperture, focalLen, thick float64, profileSegs int) {
	if profileSegs < 10 {
		profileSegs = 10
	}
	halfL := length * 0.5
	halfA := aperture * 0.5

	// Front concave specular mirror surface (normal points inward toward focal line +Y).
	fLeft := make([]uint32, profileSegs+1)
	fRight := make([]uint32, profileSegs+1)
	// Rear structural backing surface (normal points outward -Y).
	bLeft := make([]uint32, profileSegs+1)
	bRight := make([]uint32, profileSegs+1)

	for i := 0; i <= profileSegs; i++ {
		frac := float64(i) / float64(profileSegs)
		z := -halfA + aperture*frac
		y := (z * z) / (4.0 * focalLen)
		// Derivative dy/dz = z / (2*f). Tangent along +Z is (0, dy/dz, 1).
		// Inward concave normal is (0, 1, -dy/dz) normalized.
		slope := z / (2.0 * focalLen)
		inN := mslhtNorm3([3]float64{0, 1, -slope})
		outN := mslhtScale3(inN, -1)

		wInN := t.vec(inN[0], inN[1], inN[2])
		wOutN := t.vec(outN[0], outN[1], outN[2])

		fLeft[i] = b.mirror.addVert(t.pt(-halfL, y, z), wInN, 0, frac)
		fRight[i] = b.mirror.addVert(t.pt(halfL, y, z), wInN, length, frac)

		by := y - inN[1]*thick
		bz := z - inN[2]*thick
		bLeft[i] = b.frame.addVert(t.pt(-halfL, by, bz), wOutN, 0, frac)
		bRight[i] = b.frame.addVert(t.pt(halfL, by, bz), wOutN, length, frac)
	}

	for i := 0; i < profileSegs; i++ {
		b.mirror.addQuad(fLeft[i], fLeft[i+1], fRight[i+1], fRight[i])
		b.frame.addQuad(bRight[i], bRight[i+1], bLeft[i+1], bLeft[i])
	}

	// Side rim edge strips along both long edges (z = -halfA and z = +halfA).
	for _, zEdge := range []float64{-halfA, halfA} {
		yEdge := (zEdge * zEdge) / (4.0 * focalLen)
		slope := zEdge / (2.0 * focalLen)
		ang := math.Atan(slope)
		rimT := t.mul(mslhtTranslate(0, yEdge, zEdge)).mul(mslhtRotX(ang))
		b.frame.addBox(rimT, length+0.02, thick*1.6, 0.042)
	}
}

func mslhtBuildTrough(b *mslhtBuckets, opts mslhtOptions, rng *mslhtRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	tiltRad := opts.Tilt * math.Pi / 180.0

	footH := 0.022
	troughLen := W * 0.86
	aperture := math.Min(D*0.80, H*0.88)
	if aperture < 0.75 {
		aperture = 0.75
	}
	focalLen := aperture * 0.34
	pivotY := math.Max(aperture*0.52+0.25, H*0.58)
	pivotZ := D * 0.06
	strut := math.Max(0.045, math.Min(0.070, W*0.020))

	// Trough local transform: vertex at (0, -0.14, 0) relative to trunnion pivot, tilted toward +Z.
	troughPivot := mslhtTranslate(0, pivotY, pivotZ).mul(mslhtRotX(tiltRad))
	troughBase := troughPivot.mul(mslhtTranslate(0, -0.12, 0))

	// Parabolic mirror shell & backing.
	mslhtAddParabolicShell(b, troughBase, troughLen, aperture, focalLen, 0.028, 18)

	// Curved rear galvanized parabolic ribs & central torque tube.
	ribCount := int(math.Round(float64(opts.Tubes) / 3.0))
	if ribCount < 4 {
		ribCount = 4
	}
	if ribCount > 10 {
		ribCount = 10
	}
	halfL := troughLen * 0.5
	halfA := aperture * 0.5
	for i := 0; i < ribCount; i++ {
		rx := -halfL + troughLen*float64(i)/float64(ribCount-1)
		// Segmented parabolic rib arch behind the mirror.
		ribSegs := 8
		for j := 0; j < ribSegs; j++ {
			z0 := -halfA + aperture*float64(j)/float64(ribSegs)
			z1 := -halfA + aperture*float64(j+1)/float64(ribSegs)
			y0 := (z0*z0)/(4.0*focalLen) - 0.055
			y1 := (z1*z1)/(4.0*focalLen) - 0.055
			b.frame.addStrut(troughBase.pt(rx, y0, z0), troughBase.pt(rx, y1, z1), strut*0.65, strut*0.85)
		}
		// Triangular truss struts from torque tube to outer mirror rims.
		pTube := troughBase.pt(rx, -0.18, 0)
		pRimL := troughBase.pt(rx, (halfA*halfA)/(4.0*focalLen)-0.04, -halfA*0.92)
		pRimR := troughBase.pt(rx, (halfA*halfA)/(4.0*focalLen)-0.04, halfA*0.92)
		b.frame.addStrut(pTube, pRimL, strut*0.55, strut*0.55)
		b.frame.addStrut(pTube, pRimR, strut*0.55, strut*0.55)
	}

	// Heavy central torque tube running through the trunnion bearings.
	axleSpan := troughLen*0.5 + 0.16
	b.frame.addCylinder(
		troughPivot.pt(-axleSpan, -0.30, 0),
		troughPivot.pt(axleSpan, -0.30, 0),
		strut*0.85, strut*0.85, 16, true, true,
	)

	// Focal receiver tube assembly at y = focalLen in troughBase coordinates.
	recLeft := troughBase.pt(-halfL-0.08, focalLen, 0)
	recRight := troughBase.pt(halfL+0.08, focalLen, 0)
	// Outer evacuated borosilicate glass envelope around focal absorber pipe.
	b.glass.addCylinder(
		troughBase.pt(-halfL, focalLen, 0),
		troughBase.pt(halfL, focalLen, 0),
		0.048, 0.048, 16, false, false,
	)
	// Inner selective-coated absorber receiver pipe.
	b.absorber.addCylinder(recLeft, recRight, 0.026, 0.026, 12, true, true)
	// Metallic bellows end seals on the glass receiver envelope.
	for _, sx := range []float64{-1, 1} {
		sealC := troughBase.pt(sx*(halfL+0.01), focalLen, 0)
		b.endcap.addRing(sealC, troughBase.right, 0.054, 0.026, 0.055, 14)
	}

	// Receiver support pylons rising from the trough vertex to the focal tube.
	pylonCount := 3
	if troughLen >= 3.6 {
		pylonCount = 4
	}
	for i := 0; i < pylonCount; i++ {
		px := -halfL*0.84 + troughLen*0.84*float64(i)/float64(pylonCount-1)
		pVtx := troughBase.pt(px, 0.0, 0)
		pFoc := troughBase.pt(px, focalLen-0.05, 0)
		b.frame.addStrut(pVtx, pFoc, 0.024, 0.024)
		b.endcap.addRing(troughBase.pt(px, focalLen, 0), troughBase.right, 0.056, 0.047, 0.028, 14)
	}

	// Left and right galvanized A-frame trunnion pedestals with diagonal braces.
	pedX := halfL + 0.14
	zFrontFoot := pivotZ + D*0.36
	zRearFoot := pivotZ - D*0.44
	axleY := troughPivot.pt(0, -0.30, 0)[1]
	axleZ := troughPivot.pt(0, -0.30, 0)[2]

	for _, sx := range []float64{-1, 1} {
		fx := sx * pedX
		mslhtAddFootplate(b, fx, zFrontFoot, 0.18, 0.18, footH)
		mslhtAddFootplate(b, fx, zRearFoot, 0.18, 0.18, footH)

		pBearing := [3]float64{fx, axleY, axleZ}
		b.frame.addStrut([3]float64{fx, footH, zFrontFoot}, pBearing, strut, strut)
		b.frame.addStrut([3]float64{fx, footH, zRearFoot}, pBearing, strut, strut)
		b.frame.addStrut([3]float64{fx, footH + strut*0.6, zFrontFoot}, [3]float64{fx, footH + strut*0.6, zRearFoot}, strut*0.9, strut*0.9)
		b.frame.addStrut([3]float64{fx, footH + (axleY-footH)*0.48, (zFrontFoot + axleZ) * 0.5}, [3]float64{fx, footH + (axleY-footH)*0.48, (zRearFoot + axleZ) * 0.5}, strut*0.75, strut*0.75)

		// Trunnion bearing pillow-block housing.
		b.endcap.addBox(mslhtTranslate(fx, axleY, axleZ), strut*1.8, strut*2.4, strut*2.4)
		b.brass.addCylinder(
			[3]float64{fx - sx*strut*0.95, axleY, axleZ},
			[3]float64{fx + sx*strut*0.95, axleY, axleZ},
			strut*1.05, strut*1.05, 14, true, true,
		)
	}

	// Cross-frame diagonal X-braces between left and right pedestals.
	yBot := footH + 0.10
	yCross := footH + (axleY-footH)*0.60
	b.frame.addStrut([3]float64{-pedX, yBot, zRearFoot}, [3]float64{pedX, yCross, zRearFoot}, strut*0.62, strut*0.62)
	b.frame.addStrut([3]float64{pedX, yBot, zRearFoot}, [3]float64{-pedX, yCross, zRearFoot}, strut*0.62, strut*0.62)
	b.frame.addStrut([3]float64{-pedX, yBot, zRearFoot}, [3]float64{pedX, yBot, zRearFoot}, strut*0.8, strut*0.8)

	// Linear sun-tracking actuator cylinder linking rear crossbeam to torque-tube crank arm.
	crankX := rng.rangeF(-0.18, 0.18)
	pActBase := [3]float64{crankX, yBot + 0.04, zRearFoot}
	pCrank := troughPivot.pt(crankX, -0.46, -0.18)
	pActMid := mslhtScale3(mslhtAdd3(pActBase, pCrank), 0.52)
	b.frame.addCylinder(pActBase, pActMid, 0.032, 0.032, 12, true, true)
	b.brass.addCylinder(pActMid, pCrank, 0.018, 0.018, 12, false, true)
	b.frame.addStrut(troughPivot.pt(crankX, -0.30, 0), pCrank, 0.03, 0.03)

	// Rear horizontal thermal buffer / expansion tank with end caps, T&P valve, and copper rotary manifolds.
	tankR := math.Max(0.15, math.Min(0.22, H*0.115))
	tankLen := troughLen * 0.56
	yTank := math.Max(footH+tankR+0.20, axleY*0.62)
	zTank := zRearFoot + 0.14
	mslhtAddHorizontalTank(b, tankLen, tankR, yTank, zTank, rng)
	// Support legs for the rear buffer tank.
	for _, sx := range []float64{-1, 1} {
		tx := sx * tankLen * 0.36
		mslhtAddTankCradle(b, tx, yTank, zTank, tankR, strut*0.8)
		b.frame.addStrut([3]float64{tx, footH, zTank}, [3]float64{tx, yTank - tankR - 0.02, zTank}, strut*0.8, strut*0.8)
		mslhtAddFootplate(b, tx, zTank, 0.12, 0.12, footH)
	}

	// Copper rotary swivel-joint manifolds from both ends of the focal receiver down to the buffer tank.
	b.copper.addPipePath([][3]float64{
		recRight,
		{pedX + 0.06, recRight[1], recRight[2]},
		{pedX + 0.06, yTank + 0.04, zTank},
		{tankLen * 0.5, yTank + 0.04, zTank},
	}, 0.016, 10)
	b.copper.addPipePath([][3]float64{
		recLeft,
		{-pedX - 0.06, recLeft[1], recLeft[2]},
		{-pedX - 0.06, yTank - 0.04, zTank},
		{-tankLen * 0.5, yTank - 0.04, zTank},
	}, 0.016, 10)
	// Brass rotary swivel unions at receiver ends.
	b.brass.addSphere(recRight, 0.028, 10, 6)
	b.brass.addSphere(recLeft, 0.028, 10, 6)
}

// -----------------------------------------------------------------------------
// Scene assembly & GLB export
// -----------------------------------------------------------------------------

func mslhtBuildScene(opts mslhtOptions) (*scenemodel.Built, mslhtReport, error) {
	b := mslhtNewBuckets()
	rng := mslhtNewRNG(opts.Seed)

	switch opts.Style {
	case mslhtStyleTubes:
		mslhtBuildTubes(b, opts, rng)
	case mslhtStyleFlatplate:
		mslhtBuildFlatplate(b, opts, rng)
	case mslhtStyleTrough:
		mslhtBuildTrough(b, opts, rng)
	default:
		return nil, mslhtReport{}, fmt.Errorf("gen mesh solarheater: unknown style %q", opts.Style)
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shiftY := float32(minY)
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= shiftY
			}
		}
	}

	pal := mslhtMaterialPalette(opts.Material)
	makeMat := func(name string, rgb [3]float32, rough, metal float32) scenemodel.Material {
		return scenemodel.Material{
			Name:        name,
			DoubleSided: name == "solar_galvanized_frame", // seen from both sides
			BaseColor:   math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness:   rough,
			Metallic:    metal,
		}
	}

	type mslhtSpecMat struct {
		mesh *mslhtSubmesh
		mat  scenemodel.Material
	}
	specs := []mslhtSpecMat{
		{b.frame, makeMat("solar_galvanized_frame", pal.frame, pal.frameR, pal.frameM)},
		{b.tank, makeMat("solar_storage_tank", pal.tank, pal.tankR, pal.tankM)},
		{b.endcap, makeMat("solar_tank_endcap", pal.endcap, pal.endcapR, pal.endcapM)},
		{b.glass, makeMat("solar_evacuated_glass", pal.glass, pal.glassR, pal.glassM)},
		{b.absorber, makeMat("solar_selective_absorber", pal.absorber, pal.absorbR, pal.absorbM)},
		{b.mirror, makeMat("solar_parabolic_mirror", pal.mirror, pal.mirrorR, pal.mirrorM)},
		{b.copper, makeMat("solar_copper_manifold", pal.copper, pal.copperR, pal.copperM)},
		{b.brass, makeMat("solar_brass_valves", pal.brass, pal.brassR, pal.brassM)},
		{b.accent, makeMat("solar_hardware_accent", pal.accent, pal.accentR, pal.accentM)},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		matNames = append(matNames, s.mat.Name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("solar_heater")
	if err := root.AddChild(node); err != nil {
		return nil, mslhtReport{}, fmt.Errorf("gen mesh solarheater: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"solar_heater": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "solar_heater",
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

	rep := mslhtReport{
		Style:     opts.Style,
		Material:  opts.Material,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Tilt:      opts.Tilt,
		Tubes:     opts.Tubes,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mslhtCleanVec3(bMin),
		BoundsMax: mslhtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mslhtWriteGLB(outPath string, opts mslhtOptions) (mslhtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mslhtReport{}, errors.New("gen mesh solarheater: output path is required")
	}
	built, rep, err := mslhtBuildScene(opts)
	if err != nil {
		return mslhtReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mslhtReport{}, fmt.Errorf("gen mesh solarheater: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mslhtReport{}, fmt.Errorf("gen mesh solarheater: mkdir: %w", err)
	}
	if err := mslhtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mslhtReport{}, fmt.Errorf("gen mesh solarheater: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mslhtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsolarheater-*.tmp")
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

func mslhtCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
