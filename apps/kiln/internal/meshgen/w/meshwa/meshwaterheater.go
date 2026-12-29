package meshwa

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
	mwthrStyleStanding = "standing"
	mwthrStyleBoiler   = "boiler"
	mwthrStyleTankless = "tankless"

	mwthrMatEnamel     = "enamel"
	mwthrMatGalvanized = "galvanized"
	mwthrMatCastIron   = "castiron"
	mwthrMatCopper     = "copper"
	mwthrMatRusted     = "rusted"

	mwthrDefaultStyle = mwthrStyleStanding
	mwthrDefaultLit   = true
	mwthrDefaultSeed  = int64(1)

	mwthrMinDim = 0.20
	mwthrMaxDim = 6.00
)

var MeshwaterheaterCommand = &clikit.Command{
	Name:    "meshwaterheater",
	Summary: "Generate procedural basement and utility water heater and boiler tank GLBs (standing, boiler, tankless)",
	Define:  mwthrDefine,
}

type mwthrOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Lit      bool
	Seed     int64
}

type mwthrReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mwthrResult struct {
	clikit.Result
	mwthrReport
}

func mwthrValidStyle(s string) bool {
	switch s {
	case mwthrStyleStanding, mwthrStyleBoiler, mwthrStyleTankless:
		return true
	default:
		return false
	}
}

func mwthrValidMaterial(m string) bool {
	switch m {
	case mwthrMatEnamel, mwthrMatGalvanized, mwthrMatCastIron, mwthrMatCopper, mwthrMatRusted:
		return true
	default:
		return false
	}
}

func mwthrDefaultMaterialForStyle(style string) string {
	switch style {
	case mwthrStyleBoiler:
		return mwthrMatCastIron
	case mwthrStyleTankless:
		return mwthrMatEnamel
	default:
		return mwthrMatEnamel
	}
}

func mwthrDefaultDimsForStyle(style string) (width, depth, height float64) {
	switch style {
	case mwthrStyleBoiler:
		return 1.65, 0.95, 1.55
	case mwthrStyleTankless:
		return 0.48, 0.30, 0.95
	default:
		return 0.62, 0.62, 1.85
	}
}

func mwthrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mwthrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mwthrDefaultStyle, "water heater `style`: standing, boiler, or tankless; kiln gen mesh boiler is the full version of boiler")
	fs.StringVar(&material, "material", "", "tank body material `preset`: enamel, galvanized, castiron, copper, or rusted (empty uses style default)")
	fs.Float64Var(&width, "width", 0, "target overall width in `meters` (0 = style default, otherwise 0.20..6.00)")
	fs.Float64Var(&depth, "depth", 0, "target overall depth in `meters` (0 = style default, otherwise 0.20..6.00)")
	fs.Float64Var(&height, "height", 0, "target overall height in `meters` (0 = style default, otherwise 0.20..6.00)")
	fs.BoolVar(&lit, "lit", mwthrDefaultLit, "enable glowing pilot flame, firebox glow, or digital temperature readout")
	fs.Int64Var(&seed, "seed", mwthrDefaultSeed, "deterministic PRNG `seed` for valve wheel angles, dial needles, and rivet variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh waterheater takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh waterheater needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mwthrValidStyle(styleNorm) {
			return clikit.Usagef("-style must be standing, boiler, or tankless, got %q", style)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if matNorm == "" {
			matNorm = mwthrDefaultMaterialForStyle(styleNorm)
		} else if !mwthrValidMaterial(matNorm) {
			return clikit.Usagef("-material must be enamel, galvanized, castiron, copper, or rusted, got %q", material)
		}

		defW, defD, defH := mwthrDefaultDimsForStyle(styleNorm)
		if !mwthrIsFinite(width) || (width != 0 && (width < mwthrMinDim || width > mwthrMaxDim)) {
			return clikit.Usagef("-width must be 0 or in [%.2f, %.2f], got %v", mwthrMinDim, mwthrMaxDim, width)
		}
		if !mwthrIsFinite(depth) || (depth != 0 && (depth < mwthrMinDim || depth > mwthrMaxDim)) {
			return clikit.Usagef("-depth must be 0 or in [%.2f, %.2f], got %v", mwthrMinDim, mwthrMaxDim, depth)
		}
		if !mwthrIsFinite(height) || (height != 0 && (height < mwthrMinDim || height > mwthrMaxDim)) {
			return clikit.Usagef("-height must be 0 or in [%.2f, %.2f], got %v", mwthrMinDim, mwthrMaxDim, height)
		}
		if width == 0 {
			width = defW
		}
		if depth == 0 {
			depth = defD
		}
		if height == 0 {
			height = defH
		}

		opts := mwthrOptions{
			Style:    styleNorm,
			Material: matNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mwthrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwthrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshwaterheater"},
			mwthrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, width=%.2f, depth=%.2f, height=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG and rigid 3D transforms
// -----------------------------------------------------------------------------

type mwthrRNG struct {
	state uint64
}

func mwthrNewRNG(seed int64) *mwthrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwthrRNG{state: s}
}

func (r *mwthrRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mwthrRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mwthrRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mwthrTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mwthrIdentity() mwthrTransform {
	return mwthrTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mwthrTranslate(x, y, z float64) mwthrTransform {
	t := mwthrIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mwthrRotX(rad float64) mwthrTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mwthrTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mwthrRotY(rad float64) mwthrTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mwthrTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mwthrRotZ(rad float64) mwthrTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mwthrTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mwthrTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mwthrTransform) point(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mwthrTransform) mul(o mwthrTransform) mwthrTransform {
	return mwthrTransform{
		pos:   t.point(o.pos[0], o.pos[1], o.pos[2]),
		right: t.vec(o.right[0], o.right[1], o.right[2]),
		up:    t.vec(o.up[0], o.up[1], o.up[2]),
		fwd:   t.vec(o.fwd[0], o.fwd[1], o.fwd[2]),
	}
}

func mwthrNorm3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mwthrCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mwthrAlignY(p0, p1 [3]float64) (mwthrTransform, float64) {
	dx := p1[0] - p0[0]
	dy := p1[1] - p0[1]
	dz := p1[2] - p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-9 {
		return mwthrTranslate(p0[0], p0[1], p0[2]), 0
	}
	up := [3]float64{dx / length, dy / length, dz / length}
	ref := [3]float64{0, 0, 1}
	if math.Abs(up[2]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	right := mwthrNorm3(mwthrCross3(up, ref))
	fwd := mwthrNorm3(mwthrCross3(right, up))
	return mwthrTransform{
		pos:   [3]float64{(p0[0] + p1[0]) * 0.5, (p0[1] + p1[1]) * 0.5, (p0[2] + p1[2]) * 0.5},
		right: right,
		up:    up,
		fwd:   fwd,
	}, length
}

// -----------------------------------------------------------------------------
// Submesh accumulator and procedural geometry primitives
// -----------------------------------------------------------------------------

type mwthrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mwthrSubmesh) addVert(pos, norm [3]float64, u, v float64) uint32 {
	n := mwthrNorm3(norm)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(pos[0]), Y: float32(pos[1]), Z: float32(pos[2])})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mwthrSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mwthrSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

// addBox appends an axis-aligned box centered at origin in local space with dimensions (sx, sy, sz).
func (m *mwthrSubmesh) addBox(xf mwthrTransform, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n [3]float64
		p [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		wn := xf.vec(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			wp := xf.point(f.p[i][0], f.p[i][1], f.p[i][2])
			idx[i] = m.addVert(wp, wn, uvs[i][0], uvs[i][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// addFrustum appends a frustum/cylinder centered along local Y from -h/2 to +h/2.
func (m *mwthrSubmesh) addFrustum(xf mwthrTransform, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if h <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	y0, y1 := -h*0.5, h*0.5
	dr := rBot - rTop
	slopeLen := math.Sqrt(h*h + dr*dr)
	ny := dr / slopeLen
	nr := h / slopeLen

	botIdx := make([]uint32, segs+1)
	topIdx := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		th := u * 2 * math.Pi
		c, s := math.Cos(th), math.Sin(th)
		ln := [3]float64{c * nr, ny, s * nr}
		wn := xf.vec(ln[0], ln[1], ln[2])
		wp0 := xf.point(c*rBot, y0, s*rBot)
		wp1 := xf.point(c*rTop, y1, s*rTop)
		botIdx[i] = m.addVert(wp0, wn, u, 0)
		topIdx[i] = m.addVert(wp1, wn, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(botIdx[i], topIdx[i], topIdx[i+1])
		m.addTri(botIdx[i], topIdx[i+1], botIdx[i+1])
	}

	if capTop && rTop > 1e-6 {
		wn := xf.vec(0, 1, 0)
		cIdx := m.addVert(xf.point(0, y1, 0), wn, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			th := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(th), math.Sin(th)
			ring[i] = m.addVert(xf.point(c*rTop, y1, s*rTop), wn, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[i+1], ring[i])
		}
	}
	if capBot && rBot > 1e-6 {
		wn := xf.vec(0, -1, 0)
		cIdx := m.addVert(xf.point(0, y0, 0), wn, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			th := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(th), math.Sin(th)
			ring[i] = m.addVert(xf.point(c*rBot, y0, s*rBot), wn, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[i], ring[i+1])
		}
	}
}

func (m *mwthrSubmesh) addCyl(xf mwthrTransform, r, h float64, segs int) {
	m.addFrustum(xf, r, r, h, segs, true, true)
}

// addHollowRing appends a thick-walled cylindrical ring (such as a drain pan rim or pipe collar) along local Y.
func (m *mwthrSubmesh) addHollowRing(xf mwthrTransform, rOut, rIn, h float64, segs int) {
	if h <= 1e-6 || rOut <= rIn+1e-6 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	y0, y1 := -h*0.5, h*0.5

	// Outer wall
	m.addFrustum(xf, rOut, rOut, h, segs, false, false)

	// Inner wall (normals point inward)
	inBot := make([]uint32, segs+1)
	inTop := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		th := u * 2 * math.Pi
		c, s := math.Cos(th), math.Sin(th)
		wn := xf.vec(-c, 0, -s)
		inBot[i] = m.addVert(xf.point(c*rIn, y0, s*rIn), wn, u, 0)
		inTop[i] = m.addVert(xf.point(c*rIn, y1, s*rIn), wn, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(inBot[i], inTop[i+1], inTop[i])
		m.addTri(inBot[i], inBot[i+1], inTop[i+1])
	}

	// Top annulus (+Y)
	wnTop := xf.vec(0, 1, 0)
	tOut := make([]uint32, segs+1)
	tIn := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		th := u * 2 * math.Pi
		c, s := math.Cos(th), math.Sin(th)
		tOut[i] = m.addVert(xf.point(c*rOut, y1, s*rOut), wnTop, u, 1)
		tIn[i] = m.addVert(xf.point(c*rIn, y1, s*rIn), wnTop, u, 0)
	}
	for i := 0; i < segs; i++ {
		m.addTri(tIn[i], tOut[i+1], tOut[i])
		m.addTri(tIn[i], tIn[i+1], tOut[i+1])
	}

	// Bottom annulus (-Y)
	wnBot := xf.vec(0, -1, 0)
	bOut := make([]uint32, segs+1)
	bIn := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		th := u * 2 * math.Pi
		c, s := math.Cos(th), math.Sin(th)
		bOut[i] = m.addVert(xf.point(c*rOut, y0, s*rOut), wnBot, u, 1)
		bIn[i] = m.addVert(xf.point(c*rIn, y0, s*rIn), wnBot, u, 0)
	}
	for i := 0; i < segs; i++ {
		m.addTri(bIn[i], bOut[i], bOut[i+1])
		m.addTri(bIn[i], bOut[i+1], bIn[i+1])
	}
}

// addTorus appends a torus centered in the local XZ plane (axis along local Y).
func (m *mwthrSubmesh) addTorus(xf mwthrTransform, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	if majSegs < 8 {
		majSegs = 8
	}
	if minSegs < 6 {
		minSegs = 6
	}
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		th := u * 2 * math.Pi
		ct, st := math.Cos(th), math.Sin(th)
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			ph := v * 2 * math.Pi
			cp, sp := math.Cos(ph), math.Sin(ph)
			r := majorR + minorR*cp
			lp := [3]float64{r * ct, minorR * sp, r * st}
			ln := [3]float64{cp * ct, sp, cp * st}
			grid[i][j] = m.addVert(xf.point(lp[0], lp[1], lp[2]), xf.vec(ln[0], ln[1], ln[2]), u, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i][j+1]
			c := grid[i+1][j+1]
			d := grid[i+1][j]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

// addDome appends an ellipsoidal dome sitting on y=0 rising to +height along local Y.
func (m *mwthrSubmesh) addDome(xf mwthrTransform, radius, height float64, segs, rings int) {
	if radius <= 1e-6 || height <= 1e-6 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	if rings < 3 {
		rings = 3
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * (math.Pi * 0.5)
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[r] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			th := u * 2 * math.Pi
			ct, st := math.Cos(th), math.Sin(th)
			lp := [3]float64{radius * cp * ct, height * sp, radius * cp * st}
			ln := [3]float64{cp * ct / radius, sp / height, cp * st / radius}
			if r == rings {
				ln = [3]float64{0, 1, 0}
			}
			grid[r][i] = m.addVert(xf.point(lp[0], lp[1], lp[2]), xf.vec(ln[0], ln[1], ln[2]), u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for i := 0; i < segs; i++ {
			a := grid[r][i]
			b := grid[r+1][i]
			c := grid[r+1][i+1]
			d := grid[r][i+1]
			if r < rings-1 {
				m.addTri(a, b, c)
				m.addTri(a, c, d)
			} else {
				m.addTri(a, b, d)
			}
		}
	}
}

func (m *mwthrSubmesh) addSphere(xf mwthrTransform, radius float64, segs, rings int) {
	if radius <= 1e-6 {
		return
	}
	m.addDome(xf, radius, radius, segs, rings)
	m.addDome(xf.mul(mwthrRotX(math.Pi)), radius, radius, segs, rings)
}

func (m *mwthrSubmesh) addPipeSeg(p0, p1 [3]float64, radius float64, segs int) {
	xf, length := mwthrAlignY(p0, p1)
	if length <= 1e-6 {
		return
	}
	m.addCyl(xf, radius, length, segs)
}

func (m *mwthrSubmesh) addPipePath(pts [][3]float64, radius float64, segs int) {
	for i := 0; i+1 < len(pts); i++ {
		m.addPipeSeg(pts[i], pts[i+1], radius, segs)
		if i+2 < len(pts) {
			m.addSphere(mwthrTranslate(pts[i+1][0], pts[i+1][1], pts[i+1][2]), radius*1.12, segs, 4)
		}
	}
}

// -----------------------------------------------------------------------------
// Builder container and shared mechanical sub-assemblies
// -----------------------------------------------------------------------------

type mwthrBuilder struct {
	tank       *mwthrSubmesh
	galvanized *mwthrSubmesh
	copper     *mwthrSubmesh
	brass      *mwthrSubmesh
	valveRed   *mwthrSubmesh
	valveBlue  *mwthrSubmesh
	darkSteel  *mwthrSubmesh
	dialFace   *mwthrSubmesh
	glass      *mwthrSubmesh
	emissive   *mwthrSubmesh
}

func mwthrNewBuilder() *mwthrBuilder {
	return &mwthrBuilder{
		tank:       &mwthrSubmesh{},
		galvanized: &mwthrSubmesh{},
		copper:     &mwthrSubmesh{},
		brass:      &mwthrSubmesh{},
		valveRed:   &mwthrSubmesh{},
		valveBlue:  &mwthrSubmesh{},
		darkSteel:  &mwthrSubmesh{},
		dialFace:   &mwthrSubmesh{},
		glass:      &mwthrSubmesh{},
		emissive:   &mwthrSubmesh{},
	}
}

func (b *mwthrBuilder) all() []*mwthrSubmesh {
	return []*mwthrSubmesh{
		b.tank, b.galvanized, b.copper, b.brass,
		b.valveRed, b.valveBlue, b.darkSteel,
		b.dialFace, b.glass, b.emissive,
	}
}

// mwthrAddValveWheel builds a brass valve body, stem, and spoked red/blue handwheel.
// Local +Y is the valve stem axis pointing toward the handwheel.
func mwthrAddValveWheel(b *mwthrBuilder, xf mwthrTransform, wheelR float64, isHot bool, spinAngle float64) {
	wheelMesh := b.valveBlue
	if isHot {
		wheelMesh = b.valveRed
	}
	stemH := wheelR * 0.85
	// Brass hex valve bonnet & body
	b.brass.addCyl(xf, wheelR*0.42, wheelR*0.65, 6)
	b.brass.addCyl(xf.mul(mwthrTranslate(0, stemH*0.5, 0)), wheelR*0.16, stemH, 10)
	// Nut cap on wheel center
	b.brass.addCyl(xf.mul(mwthrTranslate(0, stemH+wheelR*0.14, 0)), wheelR*0.18, wheelR*0.16, 6)

	wheelXF := xf.mul(mwthrTranslate(0, stemH, 0)).mul(mwthrRotY(spinAngle))
	// Rim torus
	wheelMesh.addTorus(wheelXF, wheelR, wheelR*0.16, 18, 8)
	// Center hub
	wheelMesh.addCyl(wheelXF, wheelR*0.28, wheelR*0.22, 12)
	// 5 spokes
	for s := 0; s < 5; s++ {
		ang := float64(s) * (2 * math.Pi / 5)
		spokeXF := wheelXF.mul(mwthrRotY(ang)).mul(mwthrTranslate(wheelR*0.5, 0, 0)).mul(mwthrRotZ(math.Pi * 0.5))
		wheelMesh.addCyl(spokeXF, wheelR*0.09, wheelR*0.85, 8)
	}
}

// mwthrAddGauge builds a round analog pressure or temperature dial gauge.
// Local +Z faces outward toward the viewer.
func mwthrAddGauge(b *mwthrBuilder, xf mwthrTransform, radius float64, needleAngle float64) {
	depth := radius * 0.48
	// Brass cylindrical casing (local Y aligned to +Z)
	bodyXF := xf.mul(mwthrRotX(math.Pi * 0.5))
	b.brass.addCyl(bodyXF, radius, depth, 20)
	// Front bezel lip
	b.brass.addHollowRing(bodyXF.mul(mwthrTranslate(0, depth*0.46, 0)), radius*1.06, radius*0.86, depth*0.26, 20)
	// Dial face disc
	b.dialFace.addCyl(bodyXF.mul(mwthrTranslate(0, depth*0.48, 0)), radius*0.86, depth*0.06, 20)
	// Tick marks around the dial
	for i := 0; i < 9; i++ {
		ang := -math.Pi*0.75 + float64(i)*(math.Pi*1.5/8.0)
		tickXF := xf.mul(mwthrTranslate(math.Sin(ang)*radius*0.70, math.Cos(ang)*radius*0.70, depth*0.53)).mul(mwthrRotZ(-ang))
		b.darkSteel.addBox(tickXF, radius*0.05, radius*0.16, depth*0.04)
	}
	// Needle pivot and pointer
	b.darkSteel.addCyl(bodyXF.mul(mwthrTranslate(0, depth*0.54, 0)), radius*0.11, depth*0.08, 10)
	needleXF := xf.mul(mwthrTranslate(0, 0, depth*0.55)).mul(mwthrRotZ(needleAngle)).mul(mwthrTranslate(0, radius*0.30, 0))
	b.valveRed.addBox(needleXF, radius*0.06, radius*0.66, depth*0.03)
	// Glass lens
	b.glass.addCyl(bodyXF.mul(mwthrTranslate(0, depth*0.59, 0)), radius*0.88, depth*0.04, 20)
}

// mwthrAddDraftHood builds a galvanized conical exhaust draft hood and vertical vent flue pipe.
// Local y=0 is the mounting base on top of the tank/cabinet.
func mwthrAddDraftHood(b *mwthrBuilder, xf mwthrTransform, hoodR, hoodH, flueR, flueH float64) {
	// 4 bent galvanized support legs
	legH := hoodH * 0.42
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		lx := math.Cos(ang) * hoodR * 0.84
		lz := math.Sin(ang) * hoodR * 0.84
		legXF := xf.mul(mwthrTranslate(lx, legH*0.5, lz)).mul(mwthrRotY(-ang))
		b.galvanized.addBox(legXF, hoodR*0.14, legH, hoodR*0.08)
	}
	// Conical diverter bell
	bellH := hoodH * 0.62
	b.galvanized.addFrustum(xf.mul(mwthrTranslate(0, legH+bellH*0.5, 0)), hoodR, flueR*1.08, bellH, 20, false, false)
	// Lower rolled rim ring on bell
	b.galvanized.addTorus(xf.mul(mwthrTranslate(0, legH, 0)), hoodR, hoodR*0.045, 20, 8)
	// Transition collar
	collarY := legH + bellH
	b.galvanized.addCyl(xf.mul(mwthrTranslate(0, collarY+flueR*0.20, 0)), flueR*1.12, flueR*0.42, 18)
	// Vertical vent flue pipe
	b.galvanized.addCyl(xf.mul(mwthrTranslate(0, collarY+flueH*0.5, 0)), flueR, flueH, 18)
	// Crimped upper joint bead
	b.galvanized.addTorus(xf.mul(mwthrTranslate(0, collarY+flueH*0.62, 0)), flueR*1.03, flueR*0.06, 18, 8)
	// Top flue ring flange
	b.galvanized.addHollowRing(xf.mul(mwthrTranslate(0, collarY+flueH, 0)), flueR*1.18, flueR*0.86, flueR*0.22, 18)
}

// mwthrAddTPRelief builds a brass T&P relief valve with test lever and vertical discharge pipe to the drain pan.
func mwthrAddTPRelief(b *mwthrBuilder, mountPt [3]float64, outDirX float64, panTopY float64, pipeR float64) {
	sign := 1.0
	if outDirX < 0 {
		sign = -1.0
	}
	// Hex mounting bushing into tank wall
	stubLen := pipeR * 4.5
	valveCenter := [3]float64{mountPt[0] + sign*stubLen, mountPt[1], mountPt[2]}
	b.brass.addPipeSeg(mountPt, valveCenter, pipeR*1.35, 8)
	// Valve body cylinder (vertical)
	b.brass.addCyl(mwthrTranslate(valveCenter[0], valveCenter[1]+pipeR*0.7, valveCenter[2]), pipeR*1.45, pipeR*3.4, 10)
	// Test lever on top of relief valve
	leverXF := mwthrTranslate(valveCenter[0]+sign*pipeR*1.2, valveCenter[1]+pipeR*2.5, valveCenter[2]).mul(mwthrRotZ(-sign * 0.25))
	b.galvanized.addBox(leverXF, pipeR*3.2, pipeR*0.35, pipeR*0.7)
	// Vertical discharge pipe running down to just above the drain pan
	bottomY := panTopY + pipeR*2.0
	if bottomY < valveCenter[1]-pipeR*2.0 {
		pipeX := valveCenter[0] + sign*pipeR*0.4
		b.brass.addPipePath([][3]float64{
			valveCenter,
			{pipeX, valveCenter[1] - pipeR*1.6, valveCenter[2]},
			{pipeX, bottomY, valveCenter[2]},
		}, pipeR, 12)
		// Pipe support clip
		midY := (valveCenter[1] + bottomY) * 0.5
		b.galvanized.addBox(mwthrTranslate(mountPt[0]+sign*stubLen*0.55, midY, valveCenter[2]), stubLen*1.05, pipeR*0.8, pipeR*1.6)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Residential Standing Cylindrical Gas Water Heater
// -----------------------------------------------------------------------------

func mwthrBuildStanding(b *mwthrBuilder, opts mwthrOptions, rng *mwthrRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	panR := math.Min(w, d) * 0.5
	tankR := panR * 0.84
	panH := math.Min(0.065, h*0.04)
	tankBotY := panH * 0.32
	tankH := h * 0.72
	tankTopY := tankBotY + tankH
	domeH := tankR * 0.16

	// 1. Galvanized circular drain pan with raised rim and side drain stub
	b.galvanized.addCyl(mwthrTranslate(0, panH*0.16, 0), panR, panH*0.32, 28)
	b.galvanized.addHollowRing(mwthrTranslate(0, panH*0.58, 0), panR, panR-math.Max(0.008, panR*0.04), panH*0.84, 28)
	// Drain pan outlet stub (brass) on -X side
	b.brass.addPipeSeg([3]float64{-panR * 0.96, panH * 0.45, 0}, [3]float64{-panR - 0.045, panH * 0.45, 0}, panH*0.26, 10)

	// 2. Main cylindrical tank jacket + rolled top/bottom end bezels + subtle earthquake straps
	b.tank.addCyl(mwthrTranslate(0, tankBotY+tankH*0.5, 0), tankR, tankH, 32)
	b.tank.addDome(mwthrTranslate(0, tankTopY, 0), tankR*0.99, domeH, 32, 6)
	// Rolled sheet-metal trim rings
	b.darkSteel.addTorus(mwthrTranslate(0, tankBotY+0.015, 0), tankR*1.01, tankR*0.032, 32, 8)
	b.darkSteel.addTorus(mwthrTranslate(0, tankTopY-0.012, 0), tankR*1.01, tankR*0.032, 32, 8)
	// Two galvanized seismic retention straps around upper & lower thirds
	for _, frac := range []float64{0.28, 0.72} {
		sy := tankBotY + tankH*frac
		b.galvanized.addHollowRing(mwthrTranslate(0, sy, 0), tankR*1.022, tankR*0.998, tankH*0.022, 32)
		// Rear anchor tabs
		b.galvanized.addBox(mwthrTranslate(tankR*0.72, sy, -tankR*0.78), tankR*0.28, tankH*0.024, tankR*0.18)
		b.galvanized.addBox(mwthrTranslate(-tankR*0.72, sy, -tankR*0.78), tankR*0.28, tankH*0.024, tankR*0.18)
	}

	// 3. Top galvanized exhaust draft hood & vertical vent flue pipe
	hoodBaseY := tankTopY + domeH*0.88
	remainingH := math.Max(0.18, h-hoodBaseY)
	hoodH := remainingH * 0.36
	flueH := remainingH * 0.64
	hoodR := tankR * 0.36
	flueR := tankR * 0.17
	mwthrAddDraftHood(b, mwthrTranslate(0, hoodBaseY, 0), hoodR, hoodH, flueR, flueH)

	// 4. Twin copper hot (+X, left when facing front? -X = hot standard, +X = cold standard) inlet pipes with red/blue shutoff valve wheels
	pipeR := math.Max(0.011, tankR*0.048)
	nippleX := tankR * 0.48
	pipeTopY := hoodBaseY + remainingH*0.78
	for _, side := range []struct {
		x     float64
		isHot bool
	}{
		{-nippleX, true},
		{nippleX, false},
	} {
		baseY := tankTopY + domeH*0.52
		// Dielectric union hex fitting
		b.brass.addCyl(mwthrTranslate(side.x, baseY+pipeR*2.0, 0), pipeR*1.65, pipeR*3.4, 6)
		// Copper riser + 90-degree elbow to rear wall
		p0 := [3]float64{side.x, baseY + pipeR*3.0, 0}
		p1 := [3]float64{side.x, pipeTopY, 0}
		p2 := [3]float64{side.x, pipeTopY, -tankR * 1.12}
		b.copper.addPipePath([][3]float64{p0, p1, p2}, pipeR, 12)
		// Color-coded collar ring at base
		collarMesh := b.valveBlue
		if side.isHot {
			collarMesh = b.valveRed
		}
		collarMesh.addHollowRing(mwthrTranslate(side.x, baseY+pipeR*0.7, 0), pipeR*1.85, pipeR*1.1, pipeR*0.9, 14)

		// Shutoff valve wheel mounted mid-riser facing forward (+Z)
		valveY := baseY + (pipeTopY-baseY)*0.52
		valveXF := mwthrTranslate(side.x, valveY, 0).mul(mwthrRotX(math.Pi * 0.5))
		spin := rng.rangeF(0, math.Pi*2)
		mwthrAddValveWheel(b, valveXF, pipeR*3.2, side.isHot, spin)
	}

	// 5. Brass T&P relief valve & vertical discharge pipe on +X side
	tpY := tankBotY + tankH*0.82
	mwthrAddTPRelief(b, [3]float64{tankR * 0.96, tpY, 0}, 1.0, panH, pipeR*0.88)

	// 6. Lower front gas control box, thermostat dial, pilot tubing & glowing burner viewport
	ctrlY := tankBotY + tankH*0.24
	ctrlW := tankR * 0.54
	ctrlH := tankH * 0.13
	ctrlD := tankR * 0.30
	b.darkSteel.addBox(mwthrTranslate(0, ctrlY, tankR+ctrlD*0.42), ctrlW, ctrlH, ctrlD)

	// Temperature thermostat dial on front of gas control box
	dialR := math.Min(ctrlW, ctrlH) * 0.34
	dialZ := tankR + ctrlD*0.92
	needleAng := rng.rangeF(-0.9, 0.9)
	mwthrAddGauge(b, mwthrTranslate(-ctrlW*0.18, ctrlY+ctrlH*0.04, dialZ), dialR, needleAng)
	// Red rotary temperature knob beside dial
	knobXF := mwthrTranslate(ctrlW*0.24, ctrlY+ctrlH*0.04, dialZ+dialR*0.22).mul(mwthrRotX(math.Pi * 0.5))
	b.valveRed.addCyl(knobXF, dialR*0.58, dialR*0.55, 14)
	b.darkSteel.addBox(mwthrTranslate(ctrlW*0.24, ctrlY+ctrlH*0.04, dialZ+dialR*0.54).mul(mwthrRotZ(needleAng*0.6)), dialR*0.16, dialR*0.92, dialR*0.24)

	// Gas supply pipe entering right side of control box with brass shutoff
	gasP0 := [3]float64{ctrlW * 0.5, ctrlY, tankR + ctrlD*0.45}
	gasP1 := [3]float64{tankR * 0.86, ctrlY, tankR + ctrlD*0.45}
	gasP2 := [3]float64{tankR * 0.86, tankBotY + panH, tankR + ctrlD*0.45}
	b.darkSteel.addPipePath([][3]float64{gasP0, gasP1, gasP2}, pipeR*0.75, 10)
	b.brass.addCyl(mwthrTranslate(tankR*0.86, ctrlY-ctrlH*0.6, tankR+ctrlD*0.45), pipeR*1.15, pipeR*2.2, 6)

	// Burner access door & glowing pilot sight-glass below control box
	burnerY := tankBotY + tankH*0.08
	b.darkSteel.addBox(mwthrTranslate(0, burnerY, tankR*0.98), tankR*0.68, tankH*0.11, tankR*0.08)
	// Copper pilot & burner feed tubes from control box down into burner chamber
	b.copper.addPipePath([][3]float64{
		{-ctrlW * 0.22, ctrlY - ctrlH*0.5, tankR + ctrlD*0.35},
		{-ctrlW * 0.22, burnerY + tankH*0.03, tankR + ctrlD*0.22},
		{-ctrlW * 0.14, burnerY + tankH*0.01, tankR * 0.96},
	}, pipeR*0.35, 8)
	b.copper.addPipePath([][3]float64{
		{0, ctrlY - ctrlH*0.5, tankR + ctrlD*0.35},
		{0, burnerY + tankH*0.02, tankR + ctrlD*0.18},
		{0, burnerY, tankR * 0.95},
	}, pipeR*0.55, 8)

	// Pilot sight-glass bezel, glass pane, and glowing pilot flame core
	viewR := math.Min(tankR*0.14, tankH*0.035)
	viewZ := tankR * 1.03
	b.brass.addHollowRing(mwthrTranslate(0, burnerY, viewZ).mul(mwthrRotX(math.Pi*0.5)), viewR*1.25, viewR*0.85, viewR*0.5, 16)
	b.glass.addCyl(mwthrTranslate(0, burnerY, viewZ+viewR*0.16).mul(mwthrRotX(math.Pi*0.5)), viewR*0.88, viewR*0.12, 16)
	// Pilot glow disc / flame core inside viewport
	b.emissive.addCyl(mwthrTranslate(0, burnerY, viewZ-viewR*0.02).mul(mwthrRotX(math.Pi*0.5)), viewR*0.76, viewR*0.18, 14)

	// 7. Brass sediment drain bibb near bottom front-left
	bibbAng := -0.52
	bx := math.Sin(bibbAng) * tankR
	bz := math.Cos(bibbAng) * tankR
	bibbY := tankBotY + tankH*0.09
	b.brass.addPipeSeg([3]float64{bx * 0.95, bibbY, bz * 0.95}, [3]float64{bx * 1.24, bibbY, bz * 1.24}, pipeR*0.82, 8)
	b.brass.addPipeSeg([3]float64{bx * 1.24, bibbY, bz * 1.24}, [3]float64{bx * 1.28, bibbY - pipeR*2.2, bz * 1.28}, pipeR*0.72, 8)

	// 8. Upper front rating nameplate
	plateY := tankBotY + tankH*0.66
	b.dialFace.addBox(mwthrTranslate(0, plateY, tankR*1.005), tankR*0.52, tankH*0.085, tankR*0.025)
	b.darkSteel.addBox(mwthrTranslate(0, plateY, tankR*0.996), tankR*0.56, tankH*0.095, tankR*0.022)
}

// -----------------------------------------------------------------------------
// Style 2: Industrial Horizontal Riveted Steam Boiler Tank
// -----------------------------------------------------------------------------

func mwthrBuildBoiler(b *mwthrBuilder, opts mwthrOptions, rng *mwthrRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	panH := math.Min(0.07, h*0.048)
	drumR := math.Min(d*0.44, h*0.30)
	cylLen := math.Max(w*0.58, w-drumR*1.35)
	domeLen := math.Min(drumR*0.48, (w-cylLen)*0.48)
	drumCenterY := panH + drumR*1.24

	// 1. Rectangular steel drain pan / drip tray at base (y=0)
	panW := w * 0.96
	panD := d * 0.94
	wallT := math.Max(0.015, math.Min(panW, panD)*0.025)
	b.galvanized.addBox(mwthrTranslate(0, panH*0.18, 0), panW, panH*0.36, panD)
	b.galvanized.addBox(mwthrTranslate(0, panH*0.55, panD*0.5-wallT*0.5), panW, panH*0.9, wallT)
	b.galvanized.addBox(mwthrTranslate(0, panH*0.55, -panD*0.5+wallT*0.5), panW, panH*0.9, wallT)
	b.galvanized.addBox(mwthrTranslate(panW*0.5-wallT*0.5, panH*0.55, 0), wallT, panH*0.9, panD)
	b.galvanized.addBox(mwthrTranslate(-panW*0.5+wallT*0.5, panH*0.55, 0), wallT, panH*0.9, panD)

	// 2. Twin heavy cast-iron cradle saddles supporting the horizontal drum
	saddleH := drumCenterY - drumR*0.65
	for _, sx := range []float64{-cylLen * 0.32, cylLen * 0.32} {
		// Base foot pad inside drain pan
		b.darkSteel.addBox(mwthrTranslate(sx, panH*0.42+0.025, 0), cylLen*0.12, 0.05, drumR*1.85)
		// Twin vertical support piers
		for _, sz := range []float64{-drumR * 0.56, drumR * 0.56} {
			b.darkSteel.addBox(mwthrTranslate(sx, panH*0.42+saddleH*0.5, sz), cylLen*0.09, saddleH, drumR*0.36)
		}
		// Central web
		b.darkSteel.addBox(mwthrTranslate(sx, panH*0.42+saddleH*0.38, 0), cylLen*0.06, saddleH*0.76, drumR*1.12)
	}

	// 3. Horizontal riveted boiler drum along X axis with domed end-heads
	drumXF := mwthrTranslate(0, drumCenterY, 0).mul(mwthrRotZ(-math.Pi * 0.5))
	b.tank.addCyl(drumXF, drumR, cylLen, 32)
	// +X and -X dished end-heads
	b.tank.addDome(mwthrTranslate(cylLen*0.5, drumCenterY, 0).mul(mwthrRotZ(-math.Pi*0.5)), drumR*0.995, domeLen, 32, 6)
	b.tank.addDome(mwthrTranslate(-cylLen*0.5, drumCenterY, 0).mul(mwthrRotZ(math.Pi*0.5)), drumR*0.995, domeLen, 32, 6)

	// Circumferential lap-seam bands and dome rivet rings
	seamXs := []float64{-cylLen * 0.48, -cylLen * 0.16, cylLen * 0.16, cylLen * 0.48}
	rivetR := math.Max(0.008, drumR*0.026)
	for _, sx := range seamXs {
		bandXF := mwthrTranslate(sx, drumCenterY, 0).mul(mwthrRotZ(-math.Pi * 0.5))
		b.darkSteel.addHollowRing(bandXF, drumR*1.024, drumR*0.995, cylLen*0.032, 32)
		numRivets := 18
		for i := 0; i < numRivets; i++ {
			ang := float64(i) * (2 * math.Pi / float64(numRivets))
			ry := drumCenterY + math.Sin(ang)*(drumR*1.022)
			rz := math.Cos(ang) * (drumR * 1.022)
			b.darkSteel.addSphere(mwthrTranslate(sx, ry, rz), rivetR, 6, 3)
		}
	}

	// 4. Top steam dome & galvanized exhaust draft hood + vertical vent flue stack
	stackBaseY := drumCenterY + drumR*0.94
	remainH := math.Max(0.24, h-stackBaseY)
	// Steam dome on -X side of top
	steamDomeR := drumR * 0.34
	steamDomeH := remainH * 0.46
	b.tank.addCyl(mwthrTranslate(-cylLen*0.20, stackBaseY+steamDomeH*0.45, 0), steamDomeR, steamDomeH, 20)
	b.tank.addDome(mwthrTranslate(-cylLen*0.20, stackBaseY+steamDomeH*0.90, 0), steamDomeR*0.99, steamDomeR*0.32, 20, 4)
	b.darkSteel.addTorus(mwthrTranslate(-cylLen*0.20, stackBaseY+0.02, 0), steamDomeR*1.04, steamDomeR*0.06, 20, 6)

	// Galvanized exhaust draft hood & flue stack on +X side of top
	flueX := cylLen * 0.28
	mwthrAddDraftHood(b, mwthrTranslate(flueX, stackBaseY, 0), drumR*0.36, remainH*0.36, drumR*0.18, remainH*0.64)

	// 5. Twin copper hot/cold supply & return pipes with red/blue shutoff valve wheels
	pipeR := math.Max(0.014, drumR*0.055)
	for _, spec := range []struct {
		x     float64
		isHot bool
	}{
		{-cylLen * 0.26, true},
		{-cylLen * 0.04, false},
	} {
		topStartY := stackBaseY + steamDomeH*0.5
		if !spec.isHot {
			topStartY = stackBaseY
		}
		riserTopY := stackBaseY + remainH*0.72
		b.brass.addCyl(mwthrTranslate(spec.x, topStartY+pipeR*1.6, 0), pipeR*1.6, pipeR*2.8, 6)
		b.copper.addPipePath([][3]float64{
			{spec.x, topStartY + pipeR*2.4, 0},
			{spec.x, riserTopY, 0},
			{spec.x, riserTopY, -drumR * 1.15},
		}, pipeR, 12)
		valveY := topStartY + (riserTopY-topStartY)*0.55
		valveXF := mwthrTranslate(spec.x, valveY, 0).mul(mwthrRotX(math.Pi * 0.5))
		mwthrAddValveWheel(b, valveXF, pipeR*3.4, spec.isHot, rng.rangeF(0, math.Pi*2))
	}

	// 6. Front pressure & temperature dial gauges + water sight-glass column
	gaugeR := math.Max(0.042, drumR*0.18)
	// Two front-facing gauges mounted on brass risers on front shoulder (+Z)
	for idx, gx := range []float64{-cylLen * 0.24, cylLen * 0.04} {
		gy := drumCenterY + drumR*0.62
		gz := drumR * 0.96
		b.brass.addPipeSeg([3]float64{gx, drumCenterY + drumR*0.42, drumR * 0.72}, [3]float64{gx, gy, gz}, pipeR*0.55, 8)
		needle := rng.rangeF(-1.1, 1.1) + float64(idx)*0.35
		mwthrAddGauge(b, mwthrTranslate(gx, gy, gz), gaugeR, needle)
	}
	// Vertical water sight-glass tube on front +X side
	sgX := cylLen * 0.28
	sgZ := drumR * 1.05
	sgY0 := drumCenterY - drumR*0.36
	sgY1 := drumCenterY + drumR*0.36
	b.brass.addPipeSeg([3]float64{sgX, sgY0, drumR * 0.85}, [3]float64{sgX, sgY0, sgZ}, pipeR*0.65, 8)
	b.brass.addPipeSeg([3]float64{sgX, sgY1, drumR * 0.85}, [3]float64{sgX, sgY1, sgZ}, pipeR*0.65, 8)
	b.glass.addCyl(mwthrTranslate(sgX, (sgY0+sgY1)*0.5, sgZ), pipeR*0.58, sgY1-sgY0, 12)

	// 7. Front firebox inspection hatch with glowing furnace pilot / burner bed
	doorX := -cylLen * 0.08
	doorY := drumCenterY - drumR*0.12
	doorZ := drumR * 1.01
	doorW := cylLen * 0.26
	doorH := drumR * 0.56
	b.darkSteel.addBox(mwthrTranslate(doorX, doorY, doorZ), doorW, doorH, drumR*0.10)
	// Latch handle
	b.brass.addBox(mwthrTranslate(doorX+doorW*0.42, doorY, doorZ+drumR*0.08), doorW*0.10, doorH*0.36, drumR*0.07)
	// Glowing firebox viewport window
	b.brass.addBox(mwthrTranslate(doorX-doorW*0.06, doorY, doorZ+drumR*0.055), doorW*0.52, doorH*0.36, drumR*0.03)
	b.emissive.addBox(mwthrTranslate(doorX-doorW*0.06, doorY, doorZ+drumR*0.068), doorW*0.44, doorH*0.26, drumR*0.025)
	b.glass.addBox(mwthrTranslate(doorX-doorW*0.06, doorY, doorZ+drumR*0.082), doorW*0.46, doorH*0.28, drumR*0.012)

	// 8. Brass T&P safety relief valve & discharge pipe on +X end-head down into drain pan
	mwthrAddTPRelief(b, [3]float64{cylLen*0.5 + domeLen*0.86, drumCenterY + drumR*0.25, 0}, 1.0, panH, pipeR*0.85)
}

// -----------------------------------------------------------------------------
// Style 3: Compact Wall-Mounted Tankless Digital Gas Heater
// -----------------------------------------------------------------------------

func mwthrBuildTankless(b *mwthrBuilder, opts mwthrOptions, rng *mwthrRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	panH := math.Min(0.055, h*0.06)
	cabW := w * 0.88
	cabD := d * 0.78
	cabH := h * 0.56
	cabBotY := h * 0.24
	cabTopY := cabBotY + cabH
	cabCenterY := cabBotY + cabH*0.5

	// 1. Compact floor drain pan & twin vertical wall-mount backing rails (grounds asset cleanly at y=0)
	panW := w * 0.96
	panD := d * 0.94
	wallT := math.Max(0.010, math.Min(panW, panD)*0.04)
	b.galvanized.addBox(mwthrTranslate(0, panH*0.18, 0), panW, panH*0.36, panD)
	b.galvanized.addBox(mwthrTranslate(0, panH*0.55, panD*0.5-wallT*0.5), panW, panH*0.9, wallT)
	b.galvanized.addBox(mwthrTranslate(0, panH*0.55, -panD*0.5+wallT*0.5), panW, panH*0.9, wallT)
	b.galvanized.addBox(mwthrTranslate(panW*0.5-wallT*0.5, panH*0.55, 0), wallT, panH*0.9, panD)
	b.galvanized.addBox(mwthrTranslate(-panW*0.5+wallT*0.5, panH*0.55, 0), wallT, panH*0.9, panD)

	// Rear mounting rail channels supporting the wall-mounted cabinet
	railZ := -cabD*0.5 - 0.014
	for _, rx := range []float64{-cabW * 0.36, cabW * 0.36} {
		b.darkSteel.addBox(mwthrTranslate(rx, (panH*0.36+cabTopY+0.03)*0.5, railZ), cabW*0.08, cabTopY+0.03-panH*0.36, 0.024)
	}
	// Top and bottom wall mounting cleats
	b.darkSteel.addBox(mwthrTranslate(0, cabTopY+0.018, railZ), cabW*0.92, 0.036, 0.022)
	b.darkSteel.addBox(mwthrTranslate(0, cabBotY-0.018, railZ), cabW*0.92, 0.036, 0.022)

	// 2. Main compact powder-coated appliance cabinet with front panel bezel & intake louvers
	b.tank.addBox(mwthrTranslate(0, cabCenterY, 0), cabW, cabH, cabD)
	// Slightly stepped front service cover
	b.tank.addBox(mwthrTranslate(0, cabCenterY, cabD*0.5+0.008), cabW*0.94, cabH*0.94, 0.016)
	// Recessed side & lower intake louver slats
	for i := 0; i < 5; i++ {
		ly := cabBotY + cabH*0.14 + float64(i)*(cabH*0.032)
		b.darkSteel.addBox(mwthrTranslate(0, ly, cabD*0.5+0.017), cabW*0.58, cabH*0.014, 0.006)
	}

	// 3. Top concentric galvanized exhaust draft hood & vent flue pipe
	remainH := math.Max(0.14, h-cabTopY)
	flueR := math.Min(cabW, cabD) * 0.17
	mwthrAddDraftHood(b, mwthrTranslate(0, cabTopY, -cabD*0.06), flueR*1.75, remainH*0.38, flueR, remainH*0.62)

	// 4. Front digital LED readout screen & compact thermostat rotary dial
	panelY := cabBotY + cabH*0.58
	panelZ := cabD*0.5 + 0.018
	panelW := cabW * 0.56
	panelH := cabH * 0.22
	// Control bezel
	b.darkSteel.addBox(mwthrTranslate(0, panelY, panelZ), panelW, panelH, 0.014)
	// Glowing digital temperature readout window (left side of panel)
	scrW := panelW * 0.50
	scrH := panelH * 0.58
	scrX := -panelW * 0.16
	b.emissive.addBox(mwthrTranslate(scrX, panelY+panelH*0.04, panelZ+0.006), scrW, scrH, 0.006)
	b.glass.addBox(mwthrTranslate(scrX, panelY+panelH*0.04, panelZ+0.010), scrW*1.04, scrH*1.06, 0.004)
	// Compact thermostat temperature dial on right side of digital panel
	dialR := math.Min(panelW*0.16, panelH*0.34)
	mwthrAddGauge(b, mwthrTranslate(panelW*0.26, panelY, panelZ+0.005), dialR, rng.rangeF(-0.85, 0.85))
	// Brand / energy spec plate near top of cabinet
	b.dialFace.addBox(mwthrTranslate(0, cabBotY+cabH*0.84, panelZ-0.001), cabW*0.44, cabH*0.065, 0.004)

	// 5. Bottom utility manifold: twin copper hot/cold pipes with red/blue shutoff valve wheels, gas stub & brass T&P relief pipe
	pipeR := math.Max(0.009, cabW*0.026)
	pipeBotY := panH + pipeR*3.2
	for _, side := range []struct {
		x     float64
		isHot bool
	}{
		{-cabW * 0.26, true},
		{cabW * 0.26, false},
	} {
		// Brass isolation union at cabinet underside
		b.brass.addCyl(mwthrTranslate(side.x, cabBotY-pipeR*1.6, 0), pipeR*1.55, pipeR*3.0, 6)
		// Vertical copper pipe dropping down and turning back toward wall
		b.copper.addPipePath([][3]float64{
			{side.x, cabBotY - pipeR*2.4, 0},
			{side.x, pipeBotY, 0},
			{side.x, pipeBotY, railZ},
		}, pipeR, 12)
		// Red / blue shutoff valve wheel facing forward (+Z)
		valveY := (cabBotY + pipeBotY) * 0.52
		valveXF := mwthrTranslate(side.x, valveY, 0).mul(mwthrRotX(math.Pi * 0.5))
		mwthrAddValveWheel(b, valveXF, pipeR*3.2, side.isHot, rng.rangeF(0, math.Pi*2))
	}

	// Center gas inlet pipe with brass shutoff body
	b.darkSteel.addPipePath([][3]float64{
		{0, cabBotY, -cabD * 0.05},
		{0, pipeBotY + pipeR*1.5, -cabD * 0.05},
		{0, pipeBotY + pipeR*1.5, railZ},
	}, pipeR*0.9, 10)
	b.brass.addCyl(mwthrTranslate(0, (cabBotY+pipeBotY)*0.55, -cabD*0.05), pipeR*1.3, pipeR*2.4, 6)

	// Brass T&P relief valve & vertical discharge pipe on +X side down into drain pan
	mwthrAddTPRelief(b, [3]float64{cabW * 0.48, cabBotY + cabH*0.18, 0}, 1.0, panH, pipeR*0.85)
}

// -----------------------------------------------------------------------------
// Material palette & scene assembly
// -----------------------------------------------------------------------------

type mwthrPalette struct {
	tankRGB   [3]float32
	tankRough float32
	tankMetal float32

	emissiveRGB [3]float32
	emissiveVal math3d.Vec3
}

func mwthrMakePalette(style, matPreset string, lit bool) mwthrPalette {
	var pal mwthrPalette
	switch matPreset {
	case mwthrMatGalvanized:
		pal.tankRGB = [3]float32{0.68, 0.71, 0.74}
		pal.tankRough = 0.38
		pal.tankMetal = 0.78
	case mwthrMatCastIron:
		pal.tankRGB = [3]float32{0.20, 0.22, 0.24}
		pal.tankRough = 0.56
		pal.tankMetal = 0.72
	case mwthrMatCopper:
		pal.tankRGB = [3]float32{0.76, 0.44, 0.28}
		pal.tankRough = 0.32
		pal.tankMetal = 0.88
	case mwthrMatRusted:
		pal.tankRGB = [3]float32{0.44, 0.25, 0.16}
		pal.tankRough = 0.76
		pal.tankMetal = 0.42
	default: // mwthrMatEnamel
		pal.tankRGB = [3]float32{0.82, 0.83, 0.80}
		pal.tankRough = 0.34
		pal.tankMetal = 0.14
	}

	if lit {
		switch style {
		case mwthrStyleTankless:
			// Glowing digital cyan-green LED readout
			pal.emissiveRGB = [3]float32{0.18, 0.92, 0.68}
			pal.emissiveVal = math3d.Vec3{X: 0.35, Y: 1.85, Z: 1.35}
		case mwthrStyleBoiler:
			// Warm glowing amber-orange firebox embers
			pal.emissiveRGB = [3]float32{0.98, 0.46, 0.12}
			pal.emissiveVal = math3d.Vec3{X: 2.20, Y: 0.92, Z: 0.18}
		default: // standing
			// Warm blue-orange gas pilot flame glow
			pal.emissiveRGB = [3]float32{0.35, 0.72, 0.98}
			pal.emissiveVal = math3d.Vec3{X: 0.65, Y: 1.35, Z: 2.10}
		}
	} else {
		pal.emissiveRGB = [3]float32{0.08, 0.09, 0.10}
		pal.emissiveVal = math3d.Vec3{}
	}
	return pal
}

func mwthrBuildScene(opts mwthrOptions) (*scenemodel.Built, mwthrReport, error) {
	if !mwthrValidStyle(opts.Style) {
		return nil, mwthrReport{}, fmt.Errorf("gen mesh waterheater: unknown style %q", opts.Style)
	}
	if opts.Material == "" {
		opts.Material = mwthrDefaultMaterialForStyle(opts.Style)
	}
	if !mwthrValidMaterial(opts.Material) {
		return nil, mwthrReport{}, fmt.Errorf("gen mesh waterheater: unknown material %q", opts.Material)
	}

	rng := mwthrNewRNG(opts.Seed)
	b := mwthrNewBuilder()

	switch opts.Style {
	case mwthrStyleStanding:
		mwthrBuildStanding(b, opts, rng)
	case mwthrStyleBoiler:
		mwthrBuildBoiler(b, opts, rng)
	case mwthrStyleTankless:
		mwthrBuildTankless(b, opts, rng)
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

	pal := mwthrMakePalette(opts.Style, opts.Material, opts.Lit)
	makeMat := func(name string, rgb [3]float32, rough, metal float32, emissive math3d.Vec3) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness: rough,
			Metallic:  metal,
			Emissive:  emissive,
		}
	}

	type mwthrSpecMat struct {
		mesh *mwthrSubmesh
		mat  scenemodel.Material
	}
	specs := []mwthrSpecMat{
		{b.tank, makeMat("waterheater_tank_body", pal.tankRGB, pal.tankRough, pal.tankMetal, math3d.Vec3{})},
		{b.galvanized, makeMat("waterheater_galvanized_flue", [3]float32{0.66, 0.69, 0.72}, 0.36, 0.80, math3d.Vec3{})},
		{b.copper, makeMat("waterheater_copper_pipe", [3]float32{0.80, 0.45, 0.27}, 0.28, 0.90, math3d.Vec3{})},
		{b.brass, makeMat("waterheater_brass_fitting", [3]float32{0.78, 0.63, 0.28}, 0.30, 0.86, math3d.Vec3{})},
		{b.valveRed, makeMat("waterheater_valve_red", [3]float32{0.76, 0.14, 0.12}, 0.42, 0.18, math3d.Vec3{})},
		{b.valveBlue, makeMat("waterheater_valve_blue", [3]float32{0.12, 0.34, 0.76}, 0.42, 0.18, math3d.Vec3{})},
		{b.darkSteel, makeMat("waterheater_dark_steel", [3]float32{0.18, 0.19, 0.21}, 0.54, 0.72, math3d.Vec3{})},
		{b.dialFace, makeMat("waterheater_dial_face", [3]float32{0.92, 0.91, 0.86}, 0.48, 0.04, math3d.Vec3{})},
		{b.glass, makeMat("waterheater_glass", [3]float32{0.76, 0.86, 0.90}, 0.12, 0.08, math3d.Vec3{})},
		{b.emissive, makeMat("waterheater_emissive_glow", pal.emissiveRGB, 0.22, 0.05, pal.emissiveVal)},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		if s.mat.Emissive.X > 0 || s.mat.Emissive.Y > 0 || s.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   s.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
		matNames = append(matNames, s.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("water_heater")
	if err := root.AddChild(node); err != nil {
		return nil, mwthrReport{}, fmt.Errorf("gen mesh waterheater: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"water_heater": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "water_heater",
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

	rep := mwthrReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mwthrCleanVec3(bMin),
		BoundsMax:   mwthrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwthrWriteGLB(outPath string, opts mwthrOptions) (mwthrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwthrReport{}, errors.New("gen mesh waterheater: output path is required")
	}
	built, rep, err := mwthrBuildScene(opts)
	if err != nil {
		return mwthrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwthrReport{}, fmt.Errorf("gen mesh waterheater: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwthrReport{}, fmt.Errorf("gen mesh waterheater: mkdir: %w", err)
	}
	if err := mwthrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwthrReport{}, fmt.Errorf("gen mesh waterheater: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mwthrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshwaterheater-*.tmp")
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

func mwthrCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
