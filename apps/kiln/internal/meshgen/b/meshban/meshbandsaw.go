package meshban

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshbandsawCommand = &clikit.Command{
	Name:    "meshbandsaw",
	Summary: "Generate a procedural vertical woodshop, horizontal metal-cutting, or heavy sawmill/butcher industrial bandsaw GLB",
	Define:  mbndsDefine,
}

const (
	mbndsStyleWoodshop = "woodshop"
	mbndsStyleMetal    = "metal"
	mbndsStyleSawmill  = "sawmill"

	mbndsMatGreen     = "green"
	mbndsMatGrey      = "grey"
	mbndsMatBlue      = "blue"
	mbndsMatRed       = "red"
	mbndsMatStainless = "stainless"
	mbndsMatWeathered = "weathered"

	mbndsDefaultStyle = mbndsStyleWoodshop
	mbndsDefaultSeed  = int64(1)

	mbndsMinWidth  = 0.4
	mbndsMaxWidth  = 3.5
	mbndsMinDepth  = 0.4
	mbndsMaxDepth  = 3.5
	mbndsMinHeight = 0.6
	mbndsMaxHeight = 3.5
	mbndsNormalEps = 1e-12
)

type mbndsOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Open     float64
	Lit      bool
	Seed     int64
}

type mbndsReport struct {
	Output      string         `json:"output,omitempty"`
	Style       string         `json:"style"`
	Material    string         `json:"material"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Open        float64        `json:"open"`
	Lit         bool           `json:"lit"`
	Seed        int64          `json:"seed"`
	Meshes      int            `json:"meshes"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type mbndsResult struct {
	clikit.Result
	mbndsReport
}

func mbndsDefaultDims(style string) (w, d, h float64) {
	switch style {
	case mbndsStyleMetal:
		return 1.55, 0.85, 1.32
	case mbndsStyleSawmill:
		return 1.15, 0.98, 2.25
	default: // woodshop
		return 0.88, 0.78, 1.88
	}
}

func mbndsDefaultMaterial(style string) string {
	switch style {
	case mbndsStyleMetal:
		return mbndsMatBlue
	case mbndsStyleSawmill:
		return mbndsMatRed
	default: // woodshop
		return mbndsMatGreen
	}
}

func mbndsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		openFrac float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbndsDefaultStyle, "bandsaw `style`: woodshop, metal, or sawmill; kiln gen mesh sawmill makes the whole mill")
	fs.StringVar(&material, "material", "", "enamel/body `preset`: green, grey, blue, red, stainless, or weathered (empty uses style default)")
	fs.Float64Var(&width, "width", 0, "overall bandsaw `width` in metres (0 uses style default; range [0.4, 3.5])")
	fs.Float64Var(&depth, "depth", 0, "overall bandsaw `depth` in metres (0 uses style default; range [0.4, 3.5])")
	fs.Float64Var(&height, "height", 0, "overall bandsaw `height` in metres (0 uses style default; range [0.6, 3.5])")
	fs.Float64Var(&openFrac, "open", 0, "hinged wheel-cover door open `fraction` in [0, 1] revealing spoked wheels and toothed blade")
	fs.BoolVar(&lit, "lit", true, "include emissive gooseneck worklamp and green/red magnetic switch indicators")
	fs.Int64Var(&seed, "seed", mbndsDefaultSeed, "deterministic PRNG `seed` for detail and fence/vise positioning variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bandsaw takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bandsaw needs -o <output.glb>")
		}

		opts := mbndsOptions{
			Style:    style,
			Material: material,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Open:     openFrac,
			Lit:      lit,
			Seed:     seed,
		}
		norm, err := mbndsNormalizeOptions(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		rep, err := mbndsWriteGLB(outPath, norm)
		if err != nil {
			return err
		}

		doc := mbndsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbandsaw"},
			mbndsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, mat=%s, %.3gx%.3gx%.3gm, open=%.2f, lit=%v, seed=%d, %d verts, %d tris, mats=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Seed,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbndsNormalizeOptions(opts mbndsOptions) (mbndsOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbndsDefaultStyle
	}
	switch style {
	case mbndsStyleWoodshop, mbndsStyleMetal, mbndsStyleSawmill:
	default:
		return mbndsOptions{}, fmt.Errorf("-style must be woodshop, metal, or sawmill, got %q", opts.Style)
	}

	mat := strings.ToLower(strings.TrimSpace(opts.Material))
	if mat == "" {
		mat = mbndsDefaultMaterial(style)
	}
	switch mat {
	case mbndsMatGreen, mbndsMatGrey, mbndsMatBlue, mbndsMatRed, mbndsMatStainless, mbndsMatWeathered:
	default:
		return mbndsOptions{}, fmt.Errorf("-material must be green, grey, blue, red, stainless, or weathered, got %q", opts.Material)
	}

	defW, defD, defH := mbndsDefaultDims(style)
	w, d, h := opts.Width, opts.Depth, opts.Height

	if math.IsNaN(w) || math.IsInf(w, 0) {
		return mbndsOptions{}, fmt.Errorf("-width must be finite, got %v", opts.Width)
	}
	if w == 0 {
		w = defW
	} else if w < mbndsMinWidth || w > mbndsMaxWidth {
		return mbndsOptions{}, fmt.Errorf("-width must be in [%g, %g], got %v", mbndsMinWidth, mbndsMaxWidth, opts.Width)
	}

	if math.IsNaN(d) || math.IsInf(d, 0) {
		return mbndsOptions{}, fmt.Errorf("-depth must be finite, got %v", opts.Depth)
	}
	if d == 0 {
		d = defD
	} else if d < mbndsMinDepth || d > mbndsMaxDepth {
		return mbndsOptions{}, fmt.Errorf("-depth must be in [%g, %g], got %v", mbndsMinDepth, mbndsMaxDepth, opts.Depth)
	}

	if math.IsNaN(h) || math.IsInf(h, 0) {
		return mbndsOptions{}, fmt.Errorf("-height must be finite, got %v", opts.Height)
	}
	if h == 0 {
		h = defH
	} else if h < mbndsMinHeight || h > mbndsMaxHeight {
		return mbndsOptions{}, fmt.Errorf("-height must be in [%g, %g], got %v", mbndsMinHeight, mbndsMaxHeight, opts.Height)
	}

	if math.IsNaN(opts.Open) || math.IsInf(opts.Open, 0) || opts.Open < 0 || opts.Open > 1 {
		return mbndsOptions{}, fmt.Errorf("-open must be in [0, 1], got %v", opts.Open)
	}

	return mbndsOptions{
		Style:    style,
		Material: mat,
		Width:    w,
		Depth:    d,
		Height:   h,
		Open:     opts.Open,
		Lit:      opts.Lit,
		Seed:     opts.Seed,
	}, nil
}

// -----------------------------------------------------------------------------
// Geometry & Vector Helpers
// -----------------------------------------------------------------------------

type mbndsMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mbndsBuilderSet struct {
	bodyEnamel   mbndsMesh // painted cast-iron / steel cabinet & wheel doors
	castIron     mbndsMesh // dark charcoal raw cast iron (spoked wheels, frame ribs, trunnion, vise, motor)
	groundSteel  mbndsMesh // machined/ground cast-iron table top, miter track, shafts, vise jaws
	aluminum     mbndsMesh // extruded aluminum rip fence, throat insert, handwheel rims, dust port collar
	darkSteel    mbndsMesh // black oxide steel (hinges, latches, gooseneck conduit, hydraulic cylinder, bolts)
	rubber       mbndsMesh // matte black rubber (band wheel tires, leveling feet, grips, hose)
	safetyYellow mbndsMesh // safety yellow accents (blade guard stripe, warning decals, e-stop collar, coolant tip)
	bladeSteel   mbndsMesh // high-carbon tempered steel continuous toothed bandsaw blade
	brass        mbndsMesh // brass/copper fittings (tension scale pointer, oil sight bezel, hydraulic valve, bearings)
	lampGlow     mbndsMesh // emissive warm-white gooseneck worklamp bulb (-lit=true)
	switchGreen  mbndsMesh // emissive green START button / pilot indicator (-lit=true)
	switchRed    mbndsMesh // emissive red STOP button / standby indicator (-lit=true)
	indicatorOff mbndsMesh // unlit lamp bulb and dull switch lenses (-lit=false)
}

func (bs *mbndsBuilderSet) all() []*mbndsMesh {
	return []*mbndsMesh{
		&bs.bodyEnamel,
		&bs.castIron,
		&bs.groundSteel,
		&bs.aluminum,
		&bs.darkSteel,
		&bs.rubber,
		&bs.safetyYellow,
		&bs.bladeSteel,
		&bs.brass,
		&bs.lampGlow,
		&bs.switchGreen,
		&bs.switchRed,
		&bs.indicatorOff,
	}
}

type mbndsMatSpec struct {
	name      string
	builder   *mbndsMesh
	color     math3d.Vec4
	metallic  float32
	roughness float32
	emissive  math3d.Vec3
}

func mbndsSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mbndsRGB(r, g, b float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mbndsSRGBToLinear(r),
		Y: mbndsSRGBToLinear(g),
		Z: mbndsSRGBToLinear(b),
		W: 1,
	}
}

func mbndsVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mbndsVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mbndsVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mbndsVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mbndsVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mbndsVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mbndsVecNorm(a [3]float64) [3]float64 {
	l := mbndsVecLen(a)
	if l < mbndsNormalEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mbndsOrthonormalBasis(dir [3]float64) (u, v, w [3]float64) {
	w = mbndsVecNorm(dir)
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u = mbndsVecNorm(mbndsVecCross(ref, w))
	v = mbndsVecNorm(mbndsVecCross(w, u))
	return u, v, w
}

// mbndsRotateAroundAxis rotates point p around a line passing through origin with unit direction axis by angle radians.
func mbndsRotateAroundAxis(p, origin, axis [3]float64, angle float64) [3]float64 {
	if math.Abs(angle) < 1e-12 {
		return p
	}
	k := mbndsVecNorm(axis)
	v := mbndsVecSub(p, origin)
	ca, sa := math.Cos(angle), math.Sin(angle)
	kxv := mbndsVecCross(k, v)
	kdv := mbndsVecDot(k, v)
	res := [3]float64{
		v[0]*ca + kxv[0]*sa + k[0]*kdv*(1-ca),
		v[1]*ca + kxv[1]*sa + k[1]*kdv*(1-ca),
		v[2]*ca + kxv[2]*sa + k[2]*kdv*(1-ca),
	}
	return mbndsVecAdd(origin, res)
}

func mbndsRotateDir(dir, axis [3]float64, angle float64) [3]float64 {
	if math.Abs(angle) < 1e-12 {
		return dir
	}
	return mbndsRotateAroundAxis(dir, [3]float64{0, 0, 0}, axis, angle)
}

func (m *mbndsMesh) addVert(p, n [3]float64, uv [2]float64) uint32 {
	n = mbndsVecNorm(n)
	id := uint32(len(m.pos))
	m.pos = append(m.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.nrm = append(m.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	m.uv = append(m.uv, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return id
}

func (m *mbndsMesh) addTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

func (m *mbndsMesh) addQuad(a, b, c, d uint32) {
	m.idx = append(m.idx, a, b, c, a, c, d)
}

func (m *mbndsMesh) addOrientedBox(c, rx, ry, rz [3]float64, hx, hy, hz float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	rx = mbndsVecNorm(rx)
	ry = mbndsVecNorm(ry)
	rz = mbndsVecNorm(rz)

	corner := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			c[0] + rx[0]*sx*hx + ry[0]*sy*hy + rz[0]*sz*hz,
			c[1] + rx[1]*sx*hx + ry[1]*sy*hy + rz[1]*sz*hz,
			c[2] + rx[2]*sx*hx + ry[2]*sy*hy + rz[2]*sz*hz,
		}
	}

	faces := []struct {
		n    [3]float64
		p    [4][3]float64
		uLen float64
		vLen float64
	}{
		{rz, [4][3]float64{corner(-1, -1, 1), corner(1, -1, 1), corner(1, 1, 1), corner(-1, 1, 1)}, 2 * hx, 2 * hy},
		{mbndsVecScale(rz, -1), [4][3]float64{corner(1, -1, -1), corner(-1, -1, -1), corner(-1, 1, -1), corner(1, 1, -1)}, 2 * hx, 2 * hy},
		{rx, [4][3]float64{corner(1, -1, 1), corner(1, -1, -1), corner(1, 1, -1), corner(1, 1, 1)}, 2 * hz, 2 * hy},
		{mbndsVecScale(rx, -1), [4][3]float64{corner(-1, -1, -1), corner(-1, -1, 1), corner(-1, 1, 1), corner(-1, 1, -1)}, 2 * hz, 2 * hy},
		{ry, [4][3]float64{corner(-1, 1, 1), corner(1, 1, 1), corner(1, 1, -1), corner(-1, 1, -1)}, 2 * hx, 2 * hz},
		{mbndsVecScale(ry, -1), [4][3]float64{corner(-1, -1, -1), corner(1, -1, -1), corner(1, -1, 1), corner(-1, -1, 1)}, 2 * hx, 2 * hz},
	}

	for _, f := range faces {
		v0 := m.addVert(f.p[0], f.n, [2]float64{0, 0})
		v1 := m.addVert(f.p[1], f.n, [2]float64{f.uLen, 0})
		v2 := m.addVert(f.p[2], f.n, [2]float64{f.uLen, f.vLen})
		v3 := m.addVert(f.p[3], f.n, [2]float64{0, f.vLen})
		m.addQuad(v0, v1, v2, v3)
	}
}

func (m *mbndsMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		[3]float64{cx, cy, cz},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
		sx*0.5, sy*0.5, sz*0.5,
	)
}

func (m *mbndsMesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mbndsVecSub(p1, p0)
	length := mbndsVecLen(axis)
	if length < mbndsNormalEps || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	u, v, w := mbndsOrthonormalBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mbndsVecAdd(mbndsVecScale(u, ca), mbndsVecScale(v, sa))
		n := mbndsVecNorm(mbndsVecAdd(radial, mbndsVecScale(w, slope)))

		pos0 := mbndsVecAdd(p0, mbndsVecScale(radial, r0))
		pos1 := mbndsVecAdd(p1, mbndsVecScale(radial, r1))
		ring0[i] = m.addVert(pos0, n, [2]float64{t, 0})
		ring1[i] = m.addVert(pos1, n, [2]float64{t, length})
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mbndsVecScale(w, -1)
		ctr := m.addVert(p0, n0, [2]float64{0.5, 0.5})
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbndsVecAdd(mbndsVecScale(u, ca), mbndsVecScale(v, sa))
			pos := mbndsVecAdd(p0, mbndsVecScale(radial, r0))
			cRing[i] = m.addVert(pos, n0, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			m.addTri(ctr, cRing[i+1], cRing[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := w
		ctr := m.addVert(p1, n1, [2]float64{0.5, 0.5})
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbndsVecAdd(mbndsVecScale(u, ca), mbndsVecScale(v, sa))
			pos := mbndsVecAdd(p1, mbndsVecScale(radial, r1))
			cRing[i] = m.addVert(pos, n1, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			m.addTri(ctr, cRing[i], cRing[i+1])
		}
	}
}

// addHollowCylinder adds a thick-walled cylindrical ring/collar from p0 to p1.
func (m *mbndsMesh) addHollowCylinder(p0, p1 [3]float64, rOuter, rInner float64, segs int) {
	if rOuter <= rInner || rInner <= 0 || segs < 3 {
		return
	}
	axis := mbndsVecSub(p1, p0)
	length := mbndsVecLen(axis)
	if length < mbndsNormalEps {
		return
	}
	u, v, w := mbndsOrthonormalBasis(axis)

	out0 := make([]uint32, segs+1)
	out1 := make([]uint32, segs+1)
	in0 := make([]uint32, segs+1)
	in1 := make([]uint32, segs+1)
	cap0Out := make([]uint32, segs+1)
	cap0In := make([]uint32, segs+1)
	cap1Out := make([]uint32, segs+1)
	cap1In := make([]uint32, segs+1)

	nCap0 := mbndsVecScale(w, -1)
	nCap1 := w

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mbndsVecAdd(mbndsVecScale(u, ca), mbndsVecScale(v, sa))
		nIn := mbndsVecScale(rad, -1)

		po0 := mbndsVecAdd(p0, mbndsVecScale(rad, rOuter))
		po1 := mbndsVecAdd(p1, mbndsVecScale(rad, rOuter))
		pi0 := mbndsVecAdd(p0, mbndsVecScale(rad, rInner))
		pi1 := mbndsVecAdd(p1, mbndsVecScale(rad, rInner))

		out0[i] = m.addVert(po0, rad, [2]float64{t, 0})
		out1[i] = m.addVert(po1, rad, [2]float64{t, length})
		in0[i] = m.addVert(pi0, nIn, [2]float64{t, 0})
		in1[i] = m.addVert(pi1, nIn, [2]float64{t, length})

		cap0Out[i] = m.addVert(po0, nCap0, [2]float64{t, 1})
		cap0In[i] = m.addVert(pi0, nCap0, [2]float64{t, 0})
		cap1Out[i] = m.addVert(po1, nCap1, [2]float64{t, 1})
		cap1In[i] = m.addVert(pi1, nCap1, [2]float64{t, 0})
	}
	for i := 0; i < segs; i++ {
		m.addQuad(out0[i], out0[i+1], out1[i+1], out1[i])
		m.addQuad(in0[i], in1[i], in1[i+1], in0[i+1])
		m.addQuad(cap0In[i], cap0In[i+1], cap0Out[i+1], cap0Out[i])
		m.addQuad(cap1Out[i], cap1Out[i+1], cap1In[i+1], cap1In[i])
	}
}

// addTube sweeps a circular profile along a polyline with smooth parallel-transport frames.
func (m *mbndsMesh) addTube(pts [][3]float64, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || radius <= 0 || segs < 3 {
		return
	}
	nPts := len(pts)
	rings := make([][]uint32, nPts)

	tangent0 := mbndsVecNorm(mbndsVecSub(pts[1], pts[0]))
	u, v, _ := mbndsOrthonormalBasis(tangent0)

	cumLen := 0.0
	for k := 0; k < nPts; k++ {
		if k > 0 {
			cumLen += mbndsVecLen(mbndsVecSub(pts[k], pts[k-1]))
		}
		var tang [3]float64
		if k == 0 {
			tang = mbndsVecNorm(mbndsVecSub(pts[1], pts[0]))
		} else if k == nPts-1 {
			tang = mbndsVecNorm(mbndsVecSub(pts[k], pts[k-1]))
		} else {
			tA := mbndsVecNorm(mbndsVecSub(pts[k], pts[k-1]))
			tB := mbndsVecNorm(mbndsVecSub(pts[k+1], pts[k]))
			tang = mbndsVecNorm(mbndsVecAdd(tA, tB))
		}
		// Re-orthogonalize u, v against tang
		uProj := mbndsVecSub(u, mbndsVecScale(tang, mbndsVecDot(u, tang)))
		if mbndsVecLen(uProj) < 1e-6 {
			u, v, _ = mbndsOrthonormalBasis(tang)
		} else {
			u = mbndsVecNorm(uProj)
			v = mbndsVecNorm(mbndsVecCross(tang, u))
		}

		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbndsVecAdd(mbndsVecScale(u, ca), mbndsVecScale(v, sa))
			pos := mbndsVecAdd(pts[k], mbndsVecScale(rad, radius))
			ring[i] = m.addVert(pos, rad, [2]float64{t, cumLen})
		}
		rings[k] = ring
	}
	for k := 0; k < nPts-1; k++ {
		for i := 0; i < segs; i++ {
			m.addQuad(rings[k][i], rings[k][i+1], rings[k+1][i+1], rings[k+1][i])
		}
	}
	if capEnds {
		t0 := mbndsVecNorm(mbndsVecSub(pts[1], pts[0]))
		u0, v0, _ := mbndsOrthonormalBasis(t0)
		n0 := mbndsVecScale(t0, -1)
		c0 := m.addVert(pts[0], n0, [2]float64{0.5, 0.5})
		r0 := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbndsVecAdd(mbndsVecScale(u0, ca), mbndsVecScale(v0, sa))
			r0[i] = m.addVert(mbndsVecAdd(pts[0], mbndsVecScale(rad, radius)), n0, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			m.addTri(c0, r0[i+1], r0[i])
		}

		t1 := mbndsVecNorm(mbndsVecSub(pts[nPts-1], pts[nPts-2]))
		u1, v1, _ := mbndsOrthonormalBasis(t1)
		c1 := m.addVert(pts[nPts-1], t1, [2]float64{0.5, 0.5})
		r1 := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbndsVecAdd(mbndsVecScale(u1, ca), mbndsVecScale(v1, sa))
			r1[i] = m.addVert(mbndsVecAdd(pts[nPts-1], mbndsVecScale(rad, radius)), t1, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			m.addTri(c1, r1[i], r1[i+1])
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Mechanical Sub-Assemblies
// -----------------------------------------------------------------------------

// mbndsAddSpokedWheel builds a cast-iron spoked band wheel with urethane tire,
// hub, spokes, and retaining shaft nut. Axis is along `axis` centered at `center`.
func mbndsAddSpokedWheel(bs *mbndsBuilderSet, center, axis [3]float64, radius, width float64, spokes int) {
	u, v, w := mbndsOrthonormalBasis(axis)
	hw := width * 0.5
	p0 := mbndsVecAdd(center, mbndsVecScale(w, -hw))
	p1 := mbndsVecAdd(center, mbndsVecScale(w, hw))

	// Rubberized urethane tire around circumference
	tireThick := radius * 0.055
	rimOuter := radius - tireThick
	rimInner := rimOuter - radius*0.115
	bs.rubber.addHollowCylinder(p0, p1, radius, rimOuter, 28)

	// Cast-iron outer wheel rim
	bs.castIron.addHollowCylinder(p0, p1, rimOuter, rimInner, 28)

	// Central machined hub and shaft nut
	hubR := radius * 0.22
	hubP0 := mbndsVecAdd(center, mbndsVecScale(w, -hw*1.18))
	hubP1 := mbndsVecAdd(center, mbndsVecScale(w, hw*1.18))
	bs.castIron.addCylinder(hubP0, hubP1, hubR, hubR, 18, true, true)

	// Machined steel axle shaft & retaining nut on front face
	nutP0 := mbndsVecAdd(center, mbndsVecScale(w, hw*1.15))
	nutP1 := mbndsVecAdd(center, mbndsVecScale(w, hw*1.52))
	bs.groundSteel.addCylinder(nutP0, nutP1, hubR*0.48, hubR*0.42, 6, true, true)
	bs.brass.addCylinder(
		mbndsVecAdd(center, mbndsVecScale(w, hw*1.12)),
		mbndsVecAdd(center, mbndsVecScale(w, hw*1.25)),
		hubR*0.64, hubR*0.64, 14, true, true,
	)

	// Tapered cast-iron spokes
	if spokes < 3 {
		spokes = 6
	}
	spokeThick := width * 0.42
	for i := 0; i < spokes; i++ {
		ang := float64(i) / float64(spokes) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rDir := mbndsVecAdd(mbndsVecScale(u, ca), mbndsVecScale(v, sa))
		tDir := mbndsVecAdd(mbndsVecScale(u, -sa), mbndsVecScale(v, ca))
		sLen := (rimInner + radius*0.02) - (hubR * 0.85)
		midDist := hubR*0.85 + sLen*0.5
		mid := mbndsVecAdd(center, mbndsVecScale(rDir, midDist))
		spokeW := radius * 0.095
		bs.castIron.addOrientedBox(mid, rDir, tDir, w, sLen*0.5, spokeW*0.5, spokeThick*0.5)
	}
}

// mbndsAddHandwheel builds a spoked cast-iron adjustment/tension handwheel.
func mbndsAddHandwheel(bs *mbndsBuilderSet, center, axis [3]float64, radius float64, withCrank bool) {
	u, v, w := mbndsOrthonormalBasis(axis)
	rimT := radius * 0.14
	p0 := mbndsVecAdd(center, mbndsVecScale(w, -rimT*0.5))
	p1 := mbndsVecAdd(center, mbndsVecScale(w, rimT*0.5))

	// Outer chrome/aluminum rim
	bs.aluminum.addHollowCylinder(p0, p1, radius, radius-rimT, 20)
	// Hub
	bs.castIron.addCylinder(
		mbndsVecAdd(center, mbndsVecScale(w, -rimT*0.9)),
		mbndsVecAdd(center, mbndsVecScale(w, rimT*0.9)),
		radius*0.24, radius*0.24, 12, true, true,
	)
	// 3 spokes
	for i := 0; i < 3; i++ {
		ang := float64(i) / 3.0 * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mbndsVecAdd(mbndsVecScale(u, ca), mbndsVecScale(v, sa))
		s0 := mbndsVecAdd(center, mbndsVecScale(rad, radius*0.20))
		s1 := mbndsVecAdd(center, mbndsVecScale(rad, radius-rimT*0.5))
		bs.castIron.addCylinder(s0, s1, rimT*0.42, rimT*0.35, 8, false, false)
	}
	if withCrank {
		cBase := mbndsVecAdd(center, mbndsVecScale(u, radius*0.86))
		cTip := mbndsVecAdd(cBase, mbndsVecScale(w, radius*0.72))
		bs.rubber.addCylinder(cBase, cTip, rimT*0.48, rimT*0.56, 10, true, true)
	}
}

// mbndsAddContinuousBlade builds a continuous looped steel bandsaw blade wrapping around
// two wheels centered at cTop and cBot (both with wheel radius rWheel) in the XY plane
// (depth along Z), with periodic saw teeth along the right (+X) front cutting span.
func mbndsAddContinuousBlade(bs *mbndsBuilderSet, cTop, cBot [3]float64, rWheel, bladeWidth, bladeThick float64, teethCount int) {
	// Blade wraps over the top half of cTop (0 -> pi), down the left side (pi),
	// around the bottom half of cBot (pi -> 2*pi), and up the right cutting side (0).
	const arcSegs = 16
	var pts [][3]float64
	var outNormals [][3]float64

	// Top semicircle (0 to pi)
	for i := 0; i <= arcSegs; i++ {
		ang := float64(i) / float64(arcSegs) * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts = append(pts, [3]float64{cTop[0] + rWheel*ca, cTop[1] + rWheel*sa, cTop[2]})
		outNormals = append(outNormals, [3]float64{ca, sa, 0})
	}
	// Bottom semicircle (pi to 2*pi)
	for i := 0; i <= arcSegs; i++ {
		ang := math.Pi + float64(i)/float64(arcSegs)*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts = append(pts, [3]float64{cBot[0] + rWheel*ca, cBot[1] + rWheel*sa, cBot[2]})
		outNormals = append(outNormals, [3]float64{ca, sa, 0})
	}

	// Build closed ribbon band along pts
	n := len(pts)
	hw := bladeWidth * 0.5
	ht := bladeThick * 0.5

	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0, p1 := pts[i], pts[j]
		n0, n1 := outNormals[i], outNormals[j]
		seg := mbndsVecSub(p1, p0)
		segLen := mbndsVecLen(seg)
		if segLen < 1e-6 {
			continue
		}
		// Outer face
		o00 := mbndsVecAdd(p0, mbndsVecAdd(mbndsVecScale(n0, ht), [3]float64{0, 0, -hw}))
		o01 := mbndsVecAdd(p0, mbndsVecAdd(mbndsVecScale(n0, ht), [3]float64{0, 0, hw}))
		o11 := mbndsVecAdd(p1, mbndsVecAdd(mbndsVecScale(n1, ht), [3]float64{0, 0, hw}))
		o10 := mbndsVecAdd(p1, mbndsVecAdd(mbndsVecScale(n1, ht), [3]float64{0, 0, -hw}))
		v0 := bs.bladeSteel.addVert(o00, n0, [2]float64{0, 0})
		v1 := bs.bladeSteel.addVert(o01, n0, [2]float64{bladeWidth, 0})
		v2 := bs.bladeSteel.addVert(o11, n1, [2]float64{bladeWidth, segLen})
		v3 := bs.bladeSteel.addVert(o10, n1, [2]float64{0, segLen})
		bs.bladeSteel.addQuad(v0, v1, v2, v3)

		// Inner face
		in0 := mbndsVecScale(n0, -1)
		in1 := mbndsVecScale(n1, -1)
		i00 := mbndsVecAdd(p0, mbndsVecAdd(mbndsVecScale(n0, -ht), [3]float64{0, 0, -hw}))
		i01 := mbndsVecAdd(p0, mbndsVecAdd(mbndsVecScale(n0, -ht), [3]float64{0, 0, hw}))
		i11 := mbndsVecAdd(p1, mbndsVecAdd(mbndsVecScale(n1, -ht), [3]float64{0, 0, hw}))
		i10 := mbndsVecAdd(p1, mbndsVecAdd(mbndsVecScale(n1, -ht), [3]float64{0, 0, -hw}))
		iv0 := bs.bladeSteel.addVert(i00, in0, [2]float64{0, 0})
		iv1 := bs.bladeSteel.addVert(i10, in1, [2]float64{0, segLen})
		iv2 := bs.bladeSteel.addVert(i11, in1, [2]float64{bladeWidth, segLen})
		iv3 := bs.bladeSteel.addVert(i01, in0, [2]float64{bladeWidth, 0})
		bs.bladeSteel.addQuad(iv0, iv3, iv2, iv1)

		// Front (+Z) edge
		nzP := [3]float64{0, 0, 1}
		f0 := bs.bladeSteel.addVert(o01, nzP, [2]float64{0, 0})
		f1 := bs.bladeSteel.addVert(i01, nzP, [2]float64{bladeThick, 0})
		f2 := bs.bladeSteel.addVert(i11, nzP, [2]float64{bladeThick, segLen})
		f3 := bs.bladeSteel.addVert(o11, nzP, [2]float64{0, segLen})
		bs.bladeSteel.addQuad(f0, f3, f2, f1)

		// Back (-Z) edge
		nzN := [3]float64{0, 0, -1}
		b0 := bs.bladeSteel.addVert(i00, nzN, [2]float64{0, 0})
		b1 := bs.bladeSteel.addVert(o00, nzN, [2]float64{bladeThick, 0})
		b2 := bs.bladeSteel.addVert(o10, nzN, [2]float64{bladeThick, segLen})
		b3 := bs.bladeSteel.addVert(i10, nzN, [2]float64{0, segLen})
		bs.bladeSteel.addQuad(b0, b3, b2, b1)
	}

	// Add visible saw teeth along the right (+X) vertical cutting span facing +Z
	if teethCount < 6 {
		teethCount = 16
	}
	cutX := cTop[0] + rWheel
	yBot := cBot[1]
	yTop := cTop[1]
	span := yTop - yBot
	toothPitch := span / float64(teethCount)
	toothDepth := bladeWidth * 0.42
	for k := 0; k < teethCount; k++ {
		y0 := yBot + float64(k)*toothPitch
		yMid := y0 + toothPitch*0.35
		zFront := cTop[2] + hw + toothDepth*0.5
		bs.bladeSteel.addOrientedBox(
			[3]float64{cutX, yMid, zFront},
			[3]float64{1, 0, 0},
			mbndsVecNorm([3]float64{0, 0.85, 0.52}),
			mbndsVecNorm([3]float64{0, -0.52, 0.85}),
			bladeThick*0.65, toothPitch*0.28, toothDepth*0.5,
		)
	}
}

// mbndsAddWheelHousing builds a vertical bandsaw wheel enclosure (backplate + curved rim shroud)
// plus a hinged front cover door that swings open around the -X vertical hinge line when openFrac > 0.
func mbndsAddWheelHousing(
	bs *mbndsBuilderSet,
	center [3]float64,
	radius, depth float64,
	openFrac float64,
	doorHingeSign float64, // -1 for left-side hinge
	isUpper bool,
) {
	hd := depth * 0.5
	backZ := center[2] - hd
	frontZ := center[2] + hd
	wallT := 0.016

	// Back housing plate (octagonal-rounded enclosure box + circular bulge)
	bs.bodyEnamel.addCylinder(
		[3]float64{center[0], center[1], backZ - wallT},
		[3]float64{center[0], center[1], backZ},
		radius, radius, 28, true, true,
	)

	// Perimeter shroud wall wrapping around the wheel
	bs.bodyEnamel.addHollowCylinder(
		[3]float64{center[0], center[1], backZ},
		[3]float64{center[0], center[1], frontZ},
		radius, radius-wallT, 28,
	)

	// Inner dark cast-iron cavity backing ring
	bs.castIron.addCylinder(
		[3]float64{center[0], center[1], backZ},
		[3]float64{center[0], center[1], backZ + 0.008},
		radius-wallT*1.1, radius-wallT*1.1, 24, false, true,
	)

	// Hinged cover door (pivots around vertical hinge axis at x = center[0] + doorHingeSign*radius, z = frontZ)
	hingeOrigin := [3]float64{center[0] + doorHingeSign*radius, center[1], frontZ}
	hingeAxis := [3]float64{0, 1, 0}
	// Open up to 112 degrees outward toward +Z
	angle := openFrac * (112.0 * math.Pi / 180.0) * doorHingeSign

	// Two barrel hinges along the hinge line
	for _, dy := range []float64{-radius * 0.42, radius * 0.42} {
		hP0 := [3]float64{hingeOrigin[0], hingeOrigin[1] + dy - 0.025, hingeOrigin[2] + 0.004}
		hP1 := [3]float64{hingeOrigin[0], hingeOrigin[1] + dy + 0.025, hingeOrigin[2] + 0.004}
		bs.darkSteel.addCylinder(hP0, hP1, 0.011, 0.011, 10, true, true)
	}

	// Door disk & stamped lip rotated around hingeOrigin
	doorDepth := 0.026
	doorCenterLocal := [3]float64{center[0], center[1], frontZ + doorDepth*0.5}
	doorNormal := mbndsRotateDir([3]float64{0, 0, 1}, hingeAxis, angle)
	doorRight := mbndsRotateDir([3]float64{1, 0, 0}, hingeAxis, angle)
	doorUp := [3]float64{0, 1, 0}

	doorC := mbndsRotateAroundAxis(doorCenterLocal, hingeOrigin, hingeAxis, angle)
	doorBack := mbndsVecAdd(doorC, mbndsVecScale(doorNormal, -doorDepth*0.5))
	doorFront := mbndsVecAdd(doorC, mbndsVecScale(doorNormal, doorDepth*0.5))

	// Main door panel (slightly beveled frustum)
	bs.bodyEnamel.addCylinder(doorBack, doorFront, radius*1.01, radius*0.97, 28, true, true)

	// Stamped horizontal stiffening ribs on door exterior
	for _, ry := range []float64{-radius * 0.34, 0, radius * 0.34} {
		ribSpan := math.Sqrt(math.Max(0.01, radius*radius*0.64-ry*ry))
		ribC := mbndsVecAdd(doorFront, mbndsVecAdd(mbndsVecScale(doorUp, ry), mbndsVecScale(doorNormal, 0.007)))
		bs.bodyEnamel.addOrientedBox(ribC, doorRight, doorUp, doorNormal, ribSpan, 0.012, 0.007)
	}

	// Knurled latch knob on opposite side from hinge
	latchLocal := [3]float64{center[0] - doorHingeSign*radius*0.82, center[1], frontZ + doorDepth}
	latchBase := mbndsRotateAroundAxis(latchLocal, hingeOrigin, hingeAxis, angle)
	latchTip := mbndsVecAdd(latchBase, mbndsVecScale(doorNormal, 0.036))
	bs.darkSteel.addCylinder(latchBase, latchTip, 0.016, 0.018, 12, true, true)
	bs.aluminum.addCylinder(
		mbndsVecAdd(latchBase, mbndsVecScale(doorNormal, 0.024)),
		mbndsVecAdd(latchBase, mbndsVecScale(doorNormal, 0.038)),
		0.014, 0.014, 12, false, true,
	)

	// Safety nameplate / blade tension decal on upper door
	if isUpper {
		plateC := mbndsVecAdd(doorFront, mbndsVecAdd(mbndsVecScale(doorUp, radius*0.18), mbndsVecScale(doorNormal, 0.005)))
		bs.safetyYellow.addOrientedBox(plateC, doorRight, doorUp, doorNormal, radius*0.26, radius*0.11, 0.004)
	}
}

// mbndsAddDustPort adds a flanged cylindrical dust-collection port with hose-barb rings.
func mbndsAddDustPort(bs *mbndsBuilderSet, basePos, dir [3]float64, radius, length float64) {
	w := mbndsVecNorm(dir)
	// Mounting flange
	pFlangeEnd := mbndsVecAdd(basePos, mbndsVecScale(w, 0.016))
	bs.castIron.addCylinder(basePos, pFlangeEnd, radius*1.32, radius*1.28, 18, true, true)
	// Main hollow hose spout
	pTip := mbndsVecAdd(basePos, mbndsVecScale(w, length))
	bs.darkSteel.addHollowCylinder(pFlangeEnd, pTip, radius, radius*0.84, 20)
	// Aluminum hose clamp collar
	pCol0 := mbndsVecAdd(basePos, mbndsVecScale(w, length*0.62))
	pCol1 := mbndsVecAdd(basePos, mbndsVecScale(w, length*0.78))
	bs.aluminum.addHollowCylinder(pCol0, pCol1, radius*1.08, radius*0.99, 20)
}

// mbndsAddMotor builds a finned industrial induction motor with junction box and pulley shroud.
func mbndsAddMotor(bs *mbndsBuilderSet, center, axis [3]float64, radius, length float64) {
	u, v, w := mbndsOrthonormalBasis(axis)
	p0 := mbndsVecAdd(center, mbndsVecScale(w, -length*0.5))
	p1 := mbndsVecAdd(center, mbndsVecScale(w, length*0.5))

	// Main stator cylinder
	bs.castIron.addCylinder(p0, p1, radius, radius, 18, true, true)
	// End bells (tapered caps)
	bs.castIron.addCylinder(
		mbndsVecAdd(p0, mbndsVecScale(w, -length*0.14)),
		p0,
		radius*0.82, radius*0.96, 16, true, false,
	)
	bs.castIron.addCylinder(
		p1,
		mbndsVecAdd(p1, mbndsVecScale(w, length*0.14)),
		radius*0.96, radius*0.82, 16, false, true,
	)
	// Radial cooling fins along the body
	const finCount = 12
	for i := 0; i < finCount; i++ {
		ang := float64(i) / float64(finCount) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rDir := mbndsVecAdd(mbndsVecScale(u, ca), mbndsVecScale(v, sa))
		tDir := mbndsVecAdd(mbndsVecScale(u, -sa), mbndsVecScale(v, ca))
		finC := mbndsVecAdd(center, mbndsVecScale(rDir, radius*1.04))
		bs.castIron.addOrientedBox(finC, rDir, tDir, w, radius*0.09, radius*0.04, length*0.42)
	}
	// Top electrical terminal box
	jbC := mbndsVecAdd(center, mbndsVecScale(v, radius*1.12))
	bs.darkSteel.addOrientedBox(jbC, u, v, w, radius*0.36, radius*0.26, length*0.24)
}

// mbndsAddSwitchBox builds an industrial magnetic START/STOP starter box with green/red pushbuttons.
func mbndsAddSwitchBox(bs *mbndsBuilderSet, center, frontDir [3]float64, lit bool) {
	u, v, w := mbndsOrthonormalBasis(frontDir)
	// Ensure v points mostly up (+Y)
	if v[1] < 0 {
		v = mbndsVecScale(v, -1)
		u = mbndsVecNorm(mbndsVecCross(v, w))
	}
	// Enclosure box
	bs.darkSteel.addOrientedBox(center, u, v, w, 0.046, 0.072, 0.036)
	// Front bezel plate
	bezelC := mbndsVecAdd(center, mbndsVecScale(w, 0.038))
	bs.aluminum.addOrientedBox(bezelC, u, v, w, 0.040, 0.064, 0.004)

	// Green START button (upper, recessed inside guard collar)
	greenBase := mbndsVecAdd(bezelC, mbndsVecAdd(mbndsVecScale(v, 0.024), mbndsVecScale(w, 0.004)))
	greenTip := mbndsVecAdd(greenBase, mbndsVecScale(w, 0.012))
	bs.darkSteel.addHollowCylinder(greenBase, mbndsVecAdd(greenBase, mbndsVecScale(w, 0.014)), 0.016, 0.012, 14)
	if lit {
		bs.switchGreen.addCylinder(greenBase, greenTip, 0.011, 0.011, 14, false, true)
	} else {
		bs.indicatorOff.addCylinder(greenBase, greenTip, 0.011, 0.011, 14, false, true)
	}

	// Red STOP paddle button (lower, raised for quick palm shutoff)
	redBase := mbndsVecAdd(bezelC, mbndsVecAdd(mbndsVecScale(v, -0.022), mbndsVecScale(w, 0.004)))
	redPaddleC := mbndsVecAdd(redBase, mbndsVecScale(w, 0.014))
	if lit {
		bs.switchRed.addOrientedBox(redPaddleC, u, v, w, 0.022, 0.018, 0.010)
	} else {
		bs.indicatorOff.addOrientedBox(redPaddleC, u, v, w, 0.022, 0.018, 0.010)
	}

	// Pilot indicator jewel at top right
	pilotBase := mbndsVecAdd(bezelC, mbndsVecAdd(mbndsVecScale(u, 0.024), mbndsVecAdd(mbndsVecScale(v, 0.046), mbndsVecScale(w, 0.003))))
	pilotTip := mbndsVecAdd(pilotBase, mbndsVecScale(w, 0.008))
	if lit {
		bs.switchGreen.addCylinder(pilotBase, pilotTip, 0.006, 0.005, 10, false, true)
	} else {
		bs.indicatorOff.addCylinder(pilotBase, pilotTip, 0.006, 0.005, 10, false, true)
	}
}

// mbndsAddGooseneckLamp builds a flexible gooseneck worklamp arcing from mountPos to headPos,
// aiming down at aimPos, with a conical metal shade and warm emissive bulb when lit=true.
func mbndsAddGooseneckLamp(bs *mbndsBuilderSet, mountPos, midPos, headPos, aimPos [3]float64, lit bool) {
	// Clamp bracket at mountPos
	bs.darkSteel.addBox(mountPos[0], mountPos[1], mountPos[2], 0.044, 0.048, 0.044)

	// Smooth quadratic Bezier gooseneck flex conduit
	const steps = 14
	pts := make([][3]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		omt := 1 - t
		pts[i] = [3]float64{
			omt*omt*mountPos[0] + 2*omt*t*midPos[0] + t*t*headPos[0],
			omt*omt*mountPos[1] + 2*omt*t*midPos[1] + t*t*headPos[1],
			omt*omt*mountPos[2] + 2*omt*t*midPos[2] + t*t*headPos[2],
		}
	}
	bs.darkSteel.addTube(pts, 0.009, 10, true)

	// Conical lamp shade pointing toward aimPos
	aimDir := mbndsVecNorm(mbndsVecSub(aimPos, headPos))
	shadeEnd := mbndsVecAdd(headPos, mbndsVecScale(aimDir, 0.085))
	bs.darkSteel.addCylinder(headPos, shadeEnd, 0.020, 0.052, 16, true, false)
	// Shade rim collar
	bs.aluminum.addHollowCylinder(
		mbndsVecAdd(headPos, mbndsVecScale(aimDir, 0.078)),
		shadeEnd,
		0.053, 0.047, 16,
	)

	// Bulb / emissive lens inside shade
	bulb0 := mbndsVecAdd(headPos, mbndsVecScale(aimDir, 0.032))
	bulb1 := mbndsVecAdd(headPos, mbndsVecScale(aimDir, 0.072))
	if lit {
		bs.lampGlow.addCylinder(bulb0, bulb1, 0.022, 0.034, 14, true, true)
	} else {
		bs.indicatorOff.addCylinder(bulb0, bulb1, 0.022, 0.034, 14, true, true)
	}
}

// mbndsAddWorktable builds a ground cast-iron worktable with miter T-slot, throat insert,
// trunnion tilt cradle, front/rear fence guide rails, and extruded aluminum rip fence.
func mbndsAddWorktable(
	bs *mbndsBuilderSet,
	tableCenter [3]float64,
	tableW, tableD, tableT float64,
	bladeX, bladeZ float64,
	fenceOffsetX float64,
	fenceHeight float64,
) {
	tx, ty, tz := tableCenter[0], tableCenter[1], tableCenter[2]
	topY := ty + tableT*0.5

	// Main ground cast-iron table slab (split around a recessed miter slot on +X side of blade)
	miterX := bladeX + tableW*0.24
	miterW := 0.020
	miterDepth := 0.010

	// Lower continuous table core
	bs.castIron.addBox(tx, ty-miterDepth*0.5, tz, tableW, tableT-miterDepth, tableD)
	// Perimeter table skirt lip
	bs.castIron.addBox(tx, ty-tableT*0.75, tz+tableD*0.47, tableW, tableT*0.55, 0.016)
	bs.castIron.addBox(tx, ty-tableT*0.75, tz-tableD*0.47, tableW, tableT*0.55, 0.016)

	// Ground steel upper surface split on left and right of the miter slot
	leftMinX := tx - tableW*0.5
	leftMaxX := miterX - miterW*0.5
	rightMinX := miterX + miterW*0.5
	rightMaxX := tx + tableW*0.5
	if leftMaxX > leftMinX {
		bs.groundSteel.addBox((leftMinX+leftMaxX)*0.5, topY-miterDepth*0.5, tz, leftMaxX-leftMinX, miterDepth, tableD)
	}
	if rightMaxX > rightMinX {
		bs.groundSteel.addBox((rightMinX+rightMaxX)*0.5, topY-miterDepth*0.5, tz, rightMaxX-rightMinX, miterDepth, tableD)
	}
	// Recessed miter slot floor
	bs.darkSteel.addBox(miterX, topY-miterDepth+0.002, tz, miterW, 0.004, tableD)

	// Aluminum throat insert disk around blade entry
	bs.aluminum.addCylinder(
		[3]float64{bladeX, topY - 0.003, bladeZ},
		[3]float64{bladeX, topY + 0.002, bladeZ},
		0.032, 0.032, 18, false, true,
	)

	// Cast-iron tilting trunnion cradle underneath table
	bs.castIron.addBox(tx, ty-tableT*0.5-0.055, tz, tableW*0.42, 0.095, tableD*0.52)
	// Curved trunnion arc brackets (front & rear)
	for _, dz := range []float64{-tableD * 0.22, tableD * 0.22} {
		bs.castIron.addCylinder(
			[3]float64{tx, ty - 0.075, tz + dz - 0.014},
			[3]float64{tx, ty - 0.075, tz + dz + 0.014},
			0.095, 0.095, 16, true, true,
		)
	}
	// Tilt lock lever handle
	bs.darkSteel.addCylinder(
		[3]float64{tx, ty - 0.085, tz + tableD*0.24},
		[3]float64{tx + 0.06, ty - 0.11, tz + tableD*0.36},
		0.008, 0.008, 8, true, true,
	)
	bs.rubber.addCylinder(
		[3]float64{tx + 0.045, ty - 0.104, tz + tableD*0.33},
		[3]float64{tx + 0.068, ty - 0.114, tz + tableD*0.38},
		0.013, 0.013, 10, true, true,
	)

	// Front & rear tubular steel fence guide rails
	railW := tableW * 1.12
	railZFront := tz + tableD*0.5 + 0.026
	railZRear := tz - tableD*0.5 - 0.020
	bs.groundSteel.addCylinder(
		[3]float64{tx - railW*0.5, ty, railZFront},
		[3]float64{tx + railW*0.5, ty, railZFront},
		0.014, 0.014, 14, true, true,
	)
	bs.groundSteel.addCylinder(
		[3]float64{tx - railW*0.5, ty, railZRear},
		[3]float64{tx + railW*0.5, ty, railZRear},
		0.011, 0.011, 12, true, true,
	)
	// Rail mounting standoffs
	for _, sx := range []float64{-tableW * 0.38, tableW * 0.38} {
		bs.darkSteel.addBox(tx+sx, ty, tz+tableD*0.5+0.012, 0.022, 0.024, 0.026)
		bs.darkSteel.addBox(tx+sx, ty, tz-tableD*0.5-0.010, 0.020, 0.022, 0.020)
	}

	// Extruded aluminum rip fence riding along the rails
	fx := bladeX + fenceOffsetX
	fenceLen := tableD + 0.05
	// Fence extrusion body
	bs.aluminum.addBox(fx, topY+fenceHeight*0.5+0.002, tz, 0.036, fenceHeight, fenceLen)
	// T-slot groove strips along fence face
	bs.darkSteel.addBox(fx-0.019, topY+fenceHeight*0.35, tz, 0.004, 0.010, fenceLen*0.96)
	bs.darkSteel.addBox(fx-0.019, topY+fenceHeight*0.72, tz, 0.004, 0.010, fenceLen*0.96)
	// Front carriage lock block + cam lever handle
	bs.castIron.addBox(fx, topY+0.008, railZFront, 0.088, 0.064, 0.056)
	bs.darkSteel.addCylinder(
		[3]float64{fx + 0.028, topY + 0.012, railZFront + 0.026},
		[3]float64{fx + 0.028, topY - 0.055, railZFront + 0.055},
		0.009, 0.009, 10, true, true,
	)
	bs.rubber.addCylinder(
		[3]float64{fx + 0.028, topY - 0.035, railZFront + 0.047},
		[3]float64{fx + 0.028, topY - 0.068, railZFront + 0.062},
		0.014, 0.014, 10, true, true,
	)
	// Brass scale cursor window
	bs.brass.addBox(fx-0.036, topY+0.014, railZFront+0.018, 0.024, 0.018, 0.016)
}

// -----------------------------------------------------------------------------
// Style 1: Woodshop Vertical Cast-Iron Floor Bandsaw
// -----------------------------------------------------------------------------

func mbndsBuildWoodshop(bs *mbndsBuilderSet, rng *rand.Rand, openFrac float64, lit bool) {
	// Natural coordinates in metres (W~0.88, D~0.78, H~1.88)
	// Wheel centers at x = -0.06, lower y = 0.56, upper y = 1.54, wheelR = 0.21
	wheelX := -0.06
	wheelZ := 0.0
	wheelR := 0.21
	wheelW := 0.042
	yBotWheel := 0.56
	yTopWheel := 1.54
	housingR := wheelR + 0.045
	housingD := 0.145
	bladeX := wheelX + wheelR // +0.15

	// 1. Heavy pedestal floor cabinet base (y = 0.03 to 0.48)
	// Flared floor flange + 4 rubber leveling feet
	bs.castIron.addBox(-0.04, 0.045, 0.0, 0.62, 0.036, 0.52)
	for _, fx := range []float64{-0.27, 0.19} {
		for _, fz := range []float64{-0.21, 0.21} {
			bs.rubber.addCylinder([3]float64{fx, 0.0, fz}, [3]float64{fx, 0.030, fz}, 0.028, 0.024, 12, true, true)
		}
	}
	// Tapered cabinet pedestal body
	bs.bodyEnamel.addBox(-0.04, 0.26, 0.0, 0.54, 0.40, 0.44)
	// Front recessed cabinet louver vents
	for i := 0; i < 4; i++ {
		ly := 0.15 + float64(i)*0.045
		bs.darkSteel.addBox(-0.04, ly, 0.222, 0.28, 0.014, 0.012)
	}

	// 2. Cast-iron C-frame vertical spine column along -X connecting lower & upper housings
	colX := wheelX - wheelR - 0.035
	bs.bodyEnamel.addBox(colX, 1.05, -0.01, 0.145, 1.06, 0.175)
	// Structural cast-iron stiffening ribs along spine
	bs.castIron.addBox(colX-0.075, 1.05, -0.01, 0.024, 0.96, 0.085)
	bs.castIron.addBox(colX, 1.05, -0.105, 0.085, 0.96, 0.026)

	// 3. Lower & upper wheel housings + hinged cover doors (-open 0..1)
	mbndsAddWheelHousing(bs, [3]float64{wheelX, yBotWheel, wheelZ}, housingR, housingD, openFrac, -1, false)
	mbndsAddWheelHousing(bs, [3]float64{wheelX, yTopWheel, wheelZ}, housingR, housingD, openFrac, -1, true)

	// 4. Spoked cast-iron band wheels inside housings
	mbndsAddSpokedWheel(bs, [3]float64{wheelX, yBotWheel, wheelZ}, [3]float64{0, 0, 1}, wheelR, wheelW, 6)
	mbndsAddSpokedWheel(bs, [3]float64{wheelX, yTopWheel, wheelZ}, [3]float64{0, 0, 1}, wheelR, wheelW, 6)

	// 5. Continuous steel toothed bandsaw blade wrapping both wheels
	mbndsAddContinuousBlade(
		bs,
		[3]float64{wheelX, yTopWheel, wheelZ},
		[3]float64{wheelX, yBotWheel, wheelZ},
		wheelR+0.002, 0.018, 0.003, 22,
	)

	// 6. Upper blade tension handwheel & rear tracking knob
	tensBase := [3]float64{wheelX, yTopWheel + housingR, wheelZ}
	tensTop := [3]float64{wheelX, yTopWheel + housingR + 0.095, wheelZ}
	bs.groundSteel.addCylinder(tensBase, tensTop, 0.012, 0.012, 10, false, true)
	mbndsAddHandwheel(bs, tensTop, [3]float64{0, 1, 0}, 0.075, false)
	// Rear tracking star knob
	bs.darkSteel.addCylinder(
		[3]float64{wheelX, yTopWheel, -housingD*0.5 - 0.01},
		[3]float64{wheelX, yTopWheel, -housingD*0.5 - 0.075},
		0.010, 0.010, 10, false, true,
	)
	bs.rubber.addCylinder(
		[3]float64{wheelX, yTopWheel, -housingD*0.5 - 0.065},
		[3]float64{wheelX, yTopWheel, -housingD*0.5 - 0.095},
		0.032, 0.028, 12, true, true,
	)
	// Brass tension scale indicator on column side
	bs.brass.addBox(colX+0.076, 1.38, 0.045, 0.010, 0.075, 0.024)

	// 7. Upper blade guide post, rack-and-pinion crank & telescoping blade guard
	guideY := 1.18 + (rng.Float64()-0.5)*0.05
	bs.groundSteel.addBox(bladeX-0.036, 1.24, -0.025, 0.024, 0.34, 0.024)
	// Upper blade guide block + brass bearings
	bs.castIron.addBox(bladeX-0.010, guideY, 0.0, 0.052, 0.042, 0.054)
	bs.brass.addCylinder(
		[3]float64{bladeX - 0.015, guideY - 0.010, -0.016},
		[3]float64{bladeX + 0.015, guideY - 0.010, -0.016},
		0.011, 0.011, 10, true, true,
	)
	// Yellow/dark telescoping blade guard channel above guide block
	guardH := (yTopWheel - housingR*0.65) - guideY
	if guardH > 0.04 {
		bs.darkSteel.addBox(bladeX+0.008, guideY+guardH*0.5, 0.016, 0.026, guardH, 0.036)
		bs.safetyYellow.addBox(bladeX+0.016, guideY+guardH*0.5, 0.035, 0.014, guardH*0.86, 0.004)
	}
	// Guide-post elevation handwheel
	mbndsAddHandwheel(bs, [3]float64{colX + 0.06, 1.26, 0.11}, [3]float64{0, 0, 1}, 0.058, true)

	// 8. Ground cast-iron worktable with miter slot & extruded aluminum rip fence
	tableY := 0.96
	fenceOff := 0.12 + rng.Float64()*0.07
	mbndsAddWorktable(bs, [3]float64{bladeX + 0.03, tableY, 0.0}, 0.52, 0.46, 0.038, bladeX, wheelZ, fenceOff, 0.095)

	// 9. Rear induction motor & belt guard
	mbndsAddMotor(bs, [3]float64{-0.18, 0.34, -0.30}, [3]float64{1, 0, 0}, 0.105, 0.24)
	// Belt guard linking motor to lower wheel shaft
	bs.bodyEnamel.addOrientedBox(
		[3]float64{-0.08, 0.45, -0.18},
		[3]float64{1, 0, 0},
		mbndsVecNorm([3]float64{0, 0.78, 0.62}),
		mbndsVecNorm([3]float64{0, -0.62, 0.78}),
		0.042, 0.18, 0.048,
	)

	// 10. Lower dust-collection port (100mm / 4-inch spout protruding from lower housing)
	mbndsAddDustPort(bs, [3]float64{wheelX - housingR*0.88, yBotWheel - 0.11, -0.02}, [3]float64{-1, -0.18, -0.20}, 0.052, 0.125)

	// 11. Magnetic START/STOP power switch box on front of upper column
	mbndsAddSwitchBox(bs, [3]float64{colX + 0.01, 1.18, 0.11}, [3]float64{0.18, 0, 1}, lit)

	// 12. Gooseneck worklamp arcing from column over cutting zone
	mbndsAddGooseneckLamp(
		bs,
		[3]float64{colX + 0.05, 1.36, 0.07},
		[3]float64{colX + 0.18, 1.48, 0.24},
		[3]float64{bladeX + 0.02, 1.31, 0.18},
		[3]float64{bladeX, tableY, 0.02},
		lit,
	)
}

// -----------------------------------------------------------------------------
// Style 2: Horizontal Metal-Cutting Hydraulic Mitre Bandsaw
// -----------------------------------------------------------------------------

func mbndsBuildMetal(bs *mbndsBuilderSet, rng *rand.Rand, openFrac float64, lit bool) {
	// Natural coordinates in metres (W~1.55, D~0.85, H~1.32)
	// Heavy cabinet stand + coolant pan + cast-iron bed & mitering vise + pivoting horizontal bow.

	// 1. Cabinet stand & leveling pads (y = 0.0 to 0.64)
	bs.bodyEnamel.addBox(0.0, 0.32, 0.0, 1.12, 0.60, 0.56)
	// Base perimeter foot flange
	bs.castIron.addBox(0.0, 0.036, 0.0, 1.22, 0.032, 0.64)
	for _, fx := range []float64{-0.54, 0.54} {
		for _, fz := range []float64{-0.27, 0.27} {
			bs.rubber.addCylinder([3]float64{fx, 0.0, fz}, [3]float64{fx, 0.024, fz}, 0.030, 0.026, 12, true, true)
		}
	}
	// Front cabinet tool/coolant sump door with handle
	bs.bodyEnamel.addBox(0.0, 0.30, 0.285, 0.72, 0.44, 0.018)
	bs.darkSteel.addBox(0.28, 0.32, 0.305, 0.022, 0.095, 0.022)
	// Side louver vents
	for i := 0; i < 4; i++ {
		bs.darkSteel.addBox(0.562, 0.18+float64(i)*0.05, 0.0, 0.010, 0.016, 0.28)
	}

	// 2. Wide flanged coolant catch pan / chip tray (y = 0.62 to 0.69)
	bedY := 0.68
	bs.bodyEnamel.addBox(0.0, bedY-0.035, 0.0, 1.32, 0.030, 0.72)
	// Raised drip lips around pan perimeter
	bs.bodyEnamel.addBox(0.0, bedY-0.005, 0.352, 1.32, 0.048, 0.018)
	bs.bodyEnamel.addBox(0.0, bedY-0.005, -0.352, 1.32, 0.048, 0.018)
	bs.bodyEnamel.addBox(-0.652, bedY-0.005, 0.0, 0.018, 0.048, 0.72)
	bs.bodyEnamel.addBox(0.652, bedY-0.005, 0.0, 0.018, 0.048, 0.72)

	// 3. Ground cast-iron saw bed / worktable with miter T-slot & heavy mitering vise
	bs.groundSteel.addBox(0.04, bedY+0.022, 0.02, 0.88, 0.044, 0.44)
	// Recessed T-slot / blade kerf channel across bed
	bs.darkSteel.addBox(0.04, bedY+0.043, -0.02, 0.86, 0.006, 0.018)
	bs.darkSteel.addBox(0.04, bedY+0.043, 0.14, 0.86, 0.006, 0.018)

	// Heavy quick-action cast-iron mitering vise (swivel base + fixed jaw + sliding jaw + leadscrew)
	viseX := 0.12
	bs.castIron.addCylinder(
		[3]float64{viseX, bedY + 0.044, 0.04},
		[3]float64{viseX, bedY + 0.064, 0.04},
		0.14, 0.14, 20, false, true,
	)
	// Fixed back jaw
	bs.castIron.addBox(viseX, bedY+0.115, -0.08, 0.22, 0.11, 0.042)
	bs.groundSteel.addBox(viseX, bedY+0.115, -0.055, 0.20, 0.095, 0.012)
	// Sliding front jaw (varied slightly with seed)
	jawZ := 0.06 + rng.Float64()*0.05
	bs.castIron.addBox(viseX, bedY+0.115, jawZ, 0.22, 0.11, 0.042)
	bs.groundSteel.addBox(viseX, bedY+0.115, jawZ-0.025, 0.20, 0.095, 0.012)
	// Acme leadscrew & spoked vise handwheel protruding toward +Z
	bs.groundSteel.addCylinder(
		[3]float64{viseX, bedY + 0.105, jawZ + 0.02},
		[3]float64{viseX, bedY + 0.105, 0.40},
		0.014, 0.014, 12, false, true,
	)
	mbndsAddHandwheel(bs, [3]float64{viseX, bedY + 0.105, 0.41}, [3]float64{0, 0, 1}, 0.085, true)

	// Adjustable stock-stop / rip fence rod extending to +X
	bs.groundSteel.addCylinder(
		[3]float64{0.46, bedY + 0.06, 0.05},
		[3]float64{0.76, bedY + 0.06, 0.05},
		0.011, 0.011, 10, true, true,
	)
	bs.aluminum.addBox(0.68, bedY+0.105, 0.05, 0.024, 0.11, 0.085)

	// 4. Heavy pivot trunnion at -X end & hydraulic downfeed cylinder
	pivotPos := [3]float64{-0.44, bedY + 0.12, -0.06}
	bs.castIron.addBox(pivotPos[0], bedY+0.07, pivotPos[2], 0.18, 0.14, 0.20)
	bs.groundSteel.addCylinder(
		[3]float64{pivotPos[0], pivotPos[1], pivotPos[2] - 0.12},
		[3]float64{pivotPos[0], pivotPos[1], pivotPos[2] + 0.12},
		0.026, 0.026, 14, true, true,
	)

	// Bow pitch angle (tilted ~16 deg upward in ready stance)
	bowAngle := (15.0 + rng.Float64()*4.0) * math.Pi / 180.0
	bowAxis := [3]float64{0, 0, 1}
	bowX := mbndsRotateDir([3]float64{1, 0, 0}, bowAxis, bowAngle)
	bowY := mbndsRotateDir([3]float64{0, 1, 0}, bowAxis, bowAngle)
	bowZ := [3]float64{0, 0, 1}
	bowPt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			pivotPos[0] + bowX[0]*lx + bowY[0]*ly + bowZ[0]*lz,
			pivotPos[1] + bowX[1]*lx + bowY[1]*ly + bowZ[1]*lz,
			pivotPos[2] + bowX[2]*lx + bowY[2]*ly + bowZ[2]*lz,
		}
	}

	// Hydraulic downfeed cylinder connecting bed to bow
	hydBase := [3]float64{-0.22, bedY + 0.04, -0.22}
	hydTop := bowPt(0.32, 0.16, -0.16)
	hydMid := mbndsVecAdd(hydBase, mbndsVecScale(mbndsVecSub(hydTop, hydBase), 0.62))
	bs.darkSteel.addCylinder(hydBase, hydMid, 0.034, 0.034, 14, true, true)
	bs.groundSteel.addCylinder(hydMid, hydTop, 0.016, 0.016, 12, false, true)
	// Brass feed-rate throttle valve on cylinder
	bs.brass.addCylinder(
		mbndsVecAdd(hydMid, [3]float64{0, -0.05, 0.02}),
		mbndsVecAdd(hydMid, [3]float64{0, -0.05, 0.075}),
		0.016, 0.014, 12, true, true,
	)

	// 5. Pivoting horizontal bow frame + twin wheel housings + hinged cover doors (-open 0..1)
	wheelR := 0.165
	wheelW := 0.036
	leftWheelC := bowPt(0.14, 0.14, 0.02)
	rightWheelC := bowPt(0.96, 0.14, 0.02)

	// Heavy cast-iron bow spine connecting the two wheel housings along the top
	bs.bodyEnamel.addOrientedBox(bowPt(0.55, 0.28, -0.02), bowX, bowY, bowZ, 0.44, 0.068, 0.075)
	// Back bow guard plate spanning both wheels
	bs.bodyEnamel.addOrientedBox(bowPt(0.55, 0.14, -0.062), bowX, bowY, bowZ, 0.56, 0.19, 0.016)
	// Rounded housing shrouds around left & right wheels
	for _, wc := range [][3]float64{leftWheelC, rightWheelC} {
		bs.bodyEnamel.addHollowCylinder(
			mbndsVecAdd(wc, [3]float64{0, 0, -0.062}),
			mbndsVecAdd(wc, [3]float64{0, 0, 0.065}),
			wheelR+0.038, wheelR+0.022, 24,
		)
	}

	// Spoked cast-iron band wheels inside horizontal bow
	mbndsAddSpokedWheel(bs, leftWheelC, bowZ, wheelR, wheelW, 6)
	mbndsAddSpokedWheel(bs, rightWheelC, bowZ, wheelR, wheelW, 6)

	// Continuous toothed steel blade wrapping around the two horizontal wheels
	// Build in bow's tilted XY plane
	bladePts := make([][3]float64, 0, 34)
	bladeNrms := make([][3]float64, 0, 34)
	const bSegs = 14
	for i := 0; i <= bSegs; i++ {
		ang := -math.Pi*0.5 + float64(i)/float64(bSegs)*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mbndsVecAdd(mbndsVecScale(bowX, ca), mbndsVecScale(bowY, sa))
		bladePts = append(bladePts, mbndsVecAdd(rightWheelC, mbndsVecScale(dir, wheelR+0.002)))
		bladeNrms = append(bladeNrms, dir)
	}
	for i := 0; i <= bSegs; i++ {
		ang := math.Pi*0.5 + float64(i)/float64(bSegs)*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mbndsVecAdd(mbndsVecScale(bowX, ca), mbndsVecScale(bowY, sa))
		bladePts = append(bladePts, mbndsVecAdd(leftWheelC, mbndsVecScale(dir, wheelR+0.002)))
		bladeNrms = append(bladeNrms, dir)
	}
	bHW := 0.012
	bHT := 0.002
	for i := 0; i < len(bladePts); i++ {
		j := (i + 1) % len(bladePts)
		p0, p1 := bladePts[i], bladePts[j]
		n0, n1 := bladeNrms[i], bladeNrms[j]
		segL := mbndsVecLen(mbndsVecSub(p1, p0))
		if segL < 1e-6 {
			continue
		}
		o00 := mbndsVecAdd(p0, mbndsVecAdd(mbndsVecScale(n0, bHT), [3]float64{0, 0, -bHW}))
		o01 := mbndsVecAdd(p0, mbndsVecAdd(mbndsVecScale(n0, bHT), [3]float64{0, 0, bHW}))
		o11 := mbndsVecAdd(p1, mbndsVecAdd(mbndsVecScale(n1, bHT), [3]float64{0, 0, bHW}))
		o10 := mbndsVecAdd(p1, mbndsVecAdd(mbndsVecScale(n1, bHT), [3]float64{0, 0, -bHW}))
		v0 := bs.bladeSteel.addVert(o00, n0, [2]float64{0, 0})
		v1 := bs.bladeSteel.addVert(o01, n0, [2]float64{2 * bHW, 0})
		v2 := bs.bladeSteel.addVert(o11, n1, [2]float64{2 * bHW, segL})
		v3 := bs.bladeSteel.addVert(o10, n1, [2]float64{0, segL})
		bs.bladeSteel.addQuad(v0, v3, v2, v1)
	}
	// Saw teeth along lower cutting span between guide arms
	for k := 0; k < 20; k++ {
		t := 0.16 + float64(k)/20.0*0.68
		tp := bowPt(0.14+t*0.82, 0.14-wheelR-0.006, 0.02)
		bs.bladeSteel.addOrientedBox(tp, bowX, bowY, bowZ, 0.007, 0.006, 0.003)
	}

	// Blade guide arms straddling the cutting span
	for _, gx := range []float64{0.34, 0.76} {
		bs.castIron.addOrientedBox(bowPt(gx, 0.11, 0.02), bowX, bowY, bowZ, 0.028, 0.14, 0.036)
		bs.brass.addOrientedBox(bowPt(gx, -0.02, 0.02), bowX, bowY, bowZ, 0.032, 0.024, 0.042)
	}

	// Hinged full-bow front cover door swinging upward around the top bow edge (-open 0..1)
	doorHingeOrigin := bowPt(0.55, 0.34, 0.070)
	doorAngle := -openFrac * (105.0 * math.Pi / 180.0)
	dX := bowX
	dY := mbndsRotateDir(bowY, bowX, doorAngle)
	dZ := mbndsRotateDir(bowZ, bowX, doorAngle)
	doorC := mbndsRotateAroundAxis(bowPt(0.55, 0.16, 0.078), doorHingeOrigin, bowX, doorAngle)
	bs.bodyEnamel.addOrientedBox(doorC, dX, dY, dZ, 0.56, 0.185, 0.015)
	// Safety yellow hazard stripe & latch knobs on cover door
	stripeC := mbndsVecAdd(doorC, mbndsVecAdd(mbndsVecScale(dY, -0.14), mbndsVecScale(dZ, 0.018)))
	bs.safetyYellow.addOrientedBox(stripeC, dX, dY, dZ, 0.42, 0.018, 0.004)
	for _, lx := range []float64{-0.42, 0.42} {
		lBase := mbndsVecAdd(doorC, mbndsVecAdd(mbndsVecScale(dX, lx), mbndsVecScale(dZ, 0.016)))
		bs.darkSteel.addCylinder(lBase, mbndsVecAdd(lBase, mbndsVecScale(dZ, 0.032)), 0.015, 0.018, 10, true, true)
	}
	// Top hinges on bow cover
	for _, hx := range []float64{-0.36, 0.36} {
		hp := mbndsVecAdd(doorHingeOrigin, mbndsVecScale(bowX, hx))
		bs.darkSteel.addCylinder(
			mbndsVecAdd(hp, mbndsVecScale(bowX, -0.028)),
			mbndsVecAdd(hp, mbndsVecScale(bowX, 0.028)),
			0.011, 0.011, 10, true, true,
		)
	}

	// Blade tension handwheel at right end of bow
	mbndsAddHandwheel(bs, bowPt(1.16, 0.14, 0.02), bowX, 0.072, false)

	// Rear drive motor & worm gearbox mounted on left end of bow
	mbndsAddMotor(bs, bowPt(0.10, 0.24, -0.22), bowZ, 0.095, 0.22)
	bs.castIron.addOrientedBox(bowPt(0.14, 0.16, -0.11), bowX, bowY, bowZ, 0.085, 0.085, 0.065)

	// Segmented flexible coolant nozzle hose curving over the cutting line
	bs.rubber.addTube([][3]float64{
		{-0.14, bedY + 0.04, -0.18},
		{-0.06, bedY + 0.24, -0.14},
		{0.08, bedY + 0.26, -0.04},
		{0.16, bedY + 0.19, 0.01},
	}, 0.008, 8, true)
	bs.safetyYellow.addCylinder(
		[3]float64{0.16, bedY + 0.19, 0.01},
		[3]float64{0.18, bedY + 0.15, 0.02},
		0.009, 0.005, 8, true, true,
	)

	// 6. Rear chip/coolant extraction & dust-collection port
	mbndsAddDustPort(bs, [3]float64{-0.32, 0.36, -0.28}, [3]float64{0, -0.10, -1}, 0.048, 0.12)

	// 7. Front-left magnetic START/STOP control pedestal box + E-stop collar
	ctrlPos := [3]float64{-0.46, bedY + 0.22, 0.24}
	bs.darkSteel.addCylinder([3]float64{-0.46, bedY, 0.24}, ctrlPos, 0.018, 0.018, 10, true, true)
	mbndsAddSwitchBox(bs, ctrlPos, [3]float64{0, 0.15, 1}, lit)
	bs.safetyYellow.addCylinder(
		[3]float64{ctrlPos[0], ctrlPos[1] + 0.072, ctrlPos[2]},
		[3]float64{ctrlPos[0], ctrlPos[1] + 0.088, ctrlPos[2]},
		0.022, 0.022, 12, false, true,
	)

	// 8. Gooseneck worklamp mounted near pivot arching over the vise & cut line
	mbndsAddGooseneckLamp(
		bs,
		[3]float64{-0.38, bedY + 0.18, -0.22},
		[3]float64{-0.18, bedY + 0.56, -0.16},
		[3]float64{0.06, bedY + 0.46, -0.02},
		[3]float64{0.12, bedY + 0.06, 0.02},
		lit,
	)
}

// -----------------------------------------------------------------------------
// Style 3: Heavy Butcher / Sawmill Resaw Vertical Bandsaw
// -----------------------------------------------------------------------------

func mbndsBuildSawmill(bs *mbndsBuilderSet, rng *rand.Rand, openFrac float64, lit bool) {
	// Natural coordinates in metres (W~1.15, D~0.98, H~2.25)
	// Oversized heavy-gauge floor base, box-section twin-rib column, 8-spoke heavy band wheels,
	// wide toothed resaw blade, tall heavy-duty resaw fence, dual dust ports, industrial starter.

	wheelX := -0.08
	wheelZ := 0.0
	wheelR := 0.295
	wheelW := 0.058
	yBotWheel := 0.58
	yTopWheel := 1.78
	housingR := wheelR + 0.055
	housingD := 0.195
	bladeX := wheelX + wheelR // +0.215

	// 1. Massive bolted steel floor base with reinforced gussets
	bs.castIron.addBox(-0.02, 0.045, 0.0, 0.94, 0.050, 0.72)
	for _, fx := range []float64{-0.42, 0.38} {
		for _, fz := range []float64{-0.31, 0.31} {
			bs.rubber.addCylinder([3]float64{fx, 0.0, fz}, [3]float64{fx, 0.022, fz}, 0.036, 0.032, 12, true, true)
			bs.groundSteel.addCylinder([3]float64{fx, 0.068, fz}, [3]float64{fx, 0.088, fz}, 0.014, 0.014, 6, false, true)
		}
	}
	// Heavy lower cabinet body
	bs.bodyEnamel.addBox(-0.04, 0.30, 0.0, 0.78, 0.48, 0.56)
	// Gusset ribs on base sides
	for _, gz := range []float64{-0.22, 0.22} {
		bs.castIron.addOrientedBox(
			[3]float64{0.39, 0.15, gz},
			mbndsVecNorm([3]float64{0.75, 0.66, 0}),
			mbndsVecNorm([3]float64{-0.66, 0.75, 0}),
			[3]float64{0, 0, 1},
			0.11, 0.022, 0.020,
		)
	}

	// 2. Heavy box-section vertical column with bolted inspection plates
	colX := wheelX - wheelR - 0.055
	bs.bodyEnamel.addBox(colX, 1.18, -0.02, 0.21, 1.32, 0.24)
	bs.castIron.addBox(colX-0.11, 1.18, -0.02, 0.028, 1.24, 0.16)
	// Bolted side access hatch on column
	bs.darkSteel.addBox(colX, 1.18, 0.105, 0.14, 0.36, 0.014)

	// 3. Oversized upper & lower wheel housings + heavy hinged doors (-open 0..1)
	mbndsAddWheelHousing(bs, [3]float64{wheelX, yBotWheel, wheelZ}, housingR, housingD, openFrac, -1, false)
	mbndsAddWheelHousing(bs, [3]float64{wheelX, yTopWheel, wheelZ}, housingR, housingD, openFrac, -1, true)

	// 4. Heavy 8-spoke cast-iron band wheels
	mbndsAddSpokedWheel(bs, [3]float64{wheelX, yBotWheel, wheelZ}, [3]float64{0, 0, 1}, wheelR, wheelW, 8)
	mbndsAddSpokedWheel(bs, [3]float64{wheelX, yTopWheel, wheelZ}, [3]float64{0, 0, 1}, wheelR, wheelW, 8)

	// 5. Wide continuous steel resaw blade with aggressive gullet teeth
	mbndsAddContinuousBlade(
		bs,
		[3]float64{wheelX, yTopWheel, wheelZ},
		[3]float64{wheelX, yBotWheel, wheelZ},
		wheelR+0.003, 0.032, 0.004, 24,
	)

	// 6. Oversized spoked tension handwheel & hydraulic tension pressure gauge on top
	tensBase := [3]float64{wheelX, yTopWheel + housingR, wheelZ}
	tensTop := [3]float64{wheelX, yTopWheel + housingR + 0.115, wheelZ}
	bs.groundSteel.addCylinder(tensBase, tensTop, 0.016, 0.016, 12, false, true)
	mbndsAddHandwheel(bs, tensTop, [3]float64{0, 1, 0}, 0.105, false)
	// Brass/glass hydraulic tension gauge
	bs.brass.addCylinder(
		[3]float64{wheelX + 0.14, yTopWheel + housingR + 0.035, 0.04},
		[3]float64{wheelX + 0.14, yTopWheel + housingR + 0.035, 0.075},
		0.034, 0.034, 16, true, true,
	)

	// 7. Heavy vertical blade guide assembly, elevation crank & safety guard
	guideY := 1.32 + (rng.Float64()-0.5)*0.06
	bs.groundSteel.addBox(bladeX-0.048, 1.38, -0.03, 0.036, 0.42, 0.036)
	bs.castIron.addBox(bladeX-0.012, guideY, 0.0, 0.072, 0.056, 0.072)
	// Ceramic/brass side roller guides
	for _, gz := range []float64{-0.022, 0.022} {
		bs.brass.addCylinder(
			[3]float64{bladeX - 0.022, guideY - 0.014, gz},
			[3]float64{bladeX + 0.022, guideY - 0.014, gz},
			0.014, 0.014, 12, true, true,
		)
	}
	guardH := (yTopWheel - housingR*0.62) - guideY
	if guardH > 0.05 {
		bs.darkSteel.addBox(bladeX+0.012, guideY+guardH*0.5, 0.022, 0.036, guardH, 0.048)
		bs.safetyYellow.addBox(bladeX+0.024, guideY+guardH*0.5, 0.048, 0.018, guardH*0.88, 0.005)
	}
	mbndsAddHandwheel(bs, [3]float64{colX + 0.08, 1.42, 0.15}, [3]float64{0, 0, 1}, 0.075, true)

	// 8. Large ground cast-iron resaw worktable + tall heavy-duty extruded resaw fence
	tableY := 0.98
	fenceOff := 0.14 + rng.Float64()*0.09
	mbndsAddWorktable(bs, [3]float64{bladeX + 0.06, tableY, 0.0}, 0.68, 0.62, 0.048, bladeX, wheelZ, fenceOff, 0.185)

	// Side outfeed support roller bar on +X side of table
	bs.castIron.addBox(bladeX+0.44, tableY-0.01, 0.0, 0.05, 0.045, 0.56)
	bs.groundSteel.addCylinder(
		[3]float64{bladeX + 0.44, tableY + 0.012, -0.26},
		[3]float64{bladeX + 0.44, tableY + 0.012, 0.26},
		0.022, 0.022, 14, true, true,
	)

	// 9. Large side/rear industrial drive motor & heavy belt shroud
	mbndsAddMotor(bs, [3]float64{-0.26, 0.36, -0.38}, [3]float64{1, 0, 0}, 0.135, 0.32)
	bs.bodyEnamel.addOrientedBox(
		[3]float64{-0.12, 0.48, -0.22},
		[3]float64{1, 0, 0},
		mbndsVecNorm([3]float64{0, 0.76, 0.65}),
		mbndsVecNorm([3]float64{0, -0.65, 0.76}),
		0.056, 0.22, 0.064,
	)

	// 10. Dual heavy dust-collection ports (150mm main lower port + 100mm upper chute)
	mbndsAddDustPort(bs, [3]float64{wheelX - housingR*0.86, yBotWheel - 0.14, -0.02}, [3]float64{-1, -0.15, -0.18}, 0.072, 0.145)
	mbndsAddDustPort(bs, [3]float64{bladeX + 0.08, tableY - 0.16, -0.22}, [3]float64{0.25, -0.20, -1}, 0.048, 0.12)

	// 11. Industrial magnetic starter box on column front
	mbndsAddSwitchBox(bs, [3]float64{colX + 0.02, 1.30, 0.14}, [3]float64{0.15, 0, 1}, lit)

	// 12. Heavy-duty gooseneck worklamp arcing over resaw throat
	mbndsAddGooseneckLamp(
		bs,
		[3]float64{colX + 0.08, 1.54, 0.10},
		[3]float64{colX + 0.24, 1.66, 0.30},
		[3]float64{bladeX + 0.04, 1.44, 0.22},
		[3]float64{bladeX, tableY, 0.02},
		lit,
	)
}

// -----------------------------------------------------------------------------
// Grounding, Scaling & Tangent Computation
// -----------------------------------------------------------------------------

func mbndsMeasureBounds(bs *mbndsBuilderSet) (minV, maxV [3]float64) {
	minV = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxV = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, m := range bs.all() {
		for _, p := range m.pos {
			minV[0] = math.Min(minV[0], float64(p.X))
			minV[1] = math.Min(minV[1], float64(p.Y))
			minV[2] = math.Min(minV[2], float64(p.Z))
			maxV[0] = math.Max(maxV[0], float64(p.X))
			maxV[1] = math.Max(maxV[1], float64(p.Y))
			maxV[2] = math.Max(maxV[2], float64(p.Z))
		}
	}
	return minV, maxV
}

// mbndsGroundAndScale scales the mesh set using the closed-door reference extents
// so that open=0 matches (targetW, targetH, targetD) exactly, while open>0 swings
// doors naturally without shrinking the machine frame.
func mbndsGroundAndScale(bs *mbndsBuilderSet, refMin, refMax [3]float64, targetW, targetD, targetH float64) {
	spanX := refMax[0] - refMin[0]
	spanY := refMax[1] - refMin[1]
	spanZ := refMax[2] - refMin[2]
	if spanX < 1e-6 || spanY < 1e-6 || spanZ < 1e-6 {
		return
	}
	sx := targetW / spanX
	sy := targetH / spanY
	sz := targetD / spanZ
	cx := (refMin[0] + refMax[0]) * 0.5
	cz := (refMin[2] + refMax[2]) * 0.5
	minY := refMin[1]

	invX := 1.0 / sx
	invY := 1.0 / sy
	invZ := 1.0 / sz

	for _, m := range bs.all() {
		for i := range m.pos {
			p := m.pos[i]
			m.pos[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := m.nrm[i]
			nn := mbndsVecNorm([3]float64{
				float64(n.X) * invX,
				float64(n.Y) * invY,
				float64(n.Z) * invZ,
			})
			m.nrm[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
		}
	}
}

func mbndsComputeTangents(mesh *render3d.Mesh) {
	if n := len(mesh.Positions); n > 0 && len(mesh.Normals) == n && len(mesh.UVs) == n && scenemesh.MikkTSpaceTangents(mesh) == nil {
		return
	}
	n := len(mesh.Positions)
	if n == 0 || len(mesh.Normals) != n || len(mesh.UVs) != n {
		return
	}
	tan1 := make([][3]float64, n)
	tan2 := make([][3]float64, n)

	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		i0, i1, i2 := mesh.Indices[i], mesh.Indices[i+1], mesh.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0, p1, p2 := mesh.Positions[i0], mesh.Positions[i1], mesh.Positions[i2]
		w0, w1, w2 := mesh.UVs[i0], mesh.UVs[i1], mesh.UVs[i2]

		x1 := float64(p1.X - p0.X)
		x2 := float64(p2.X - p0.X)
		y1 := float64(p1.Y - p0.Y)
		y2 := float64(p2.Y - p0.Y)
		z1 := float64(p1.Z - p0.Z)
		z2 := float64(p2.Z - p0.Z)

		s1 := float64(w1.X - w0.X)
		s2 := float64(w2.X - w0.X)
		t1 := float64(w1.Y - w0.Y)
		t2 := float64(w2.Y - w0.Y)

		det := s1*t2 - s2*t1
		if math.Abs(det) < 1e-12 {
			continue
		}
		r := 1.0 / det
		sdir := [3]float64{(t2*x1 - t1*x2) * r, (t2*y1 - t1*y2) * r, (t2*z1 - t1*z2) * r}
		tdir := [3]float64{(s1*x2 - s2*x1) * r, (s1*y2 - s2*y1) * r, (s1*z2 - s2*z1) * r}

		for _, idx := range [3]uint32{i0, i1, i2} {
			tan1[idx] = mbndsVecAdd(tan1[idx], sdir)
			tan2[idx] = mbndsVecAdd(tan2[idx], tdir)
		}
	}

	mesh.Tangents = make([]math3d.Vec4, n)
	for i := 0; i < n; i++ {
		nrm := [3]float64{float64(mesh.Normals[i].X), float64(mesh.Normals[i].Y), float64(mesh.Normals[i].Z)}
		t := tan1[i]
		dot := mbndsVecDot(nrm, t)
		ortho := mbndsVecSub(t, mbndsVecScale(nrm, dot))
		if mbndsVecLen(ortho) < 1e-8 {
			u, _, _ := mbndsOrthonormalBasis(nrm)
			mesh.Tangents[i] = math3d.Vec4{X: float32(u[0]), Y: float32(u[1]), Z: float32(u[2]), W: 1}
			continue
		}
		ortho = mbndsVecNorm(ortho)
		handed := 1.0
		if mbndsVecDot(mbndsVecCross(nrm, t), tan2[i]) < 0 {
			handed = -1.0
		}
		mesh.Tangents[i] = math3d.Vec4{X: float32(ortho[0]), Y: float32(ortho[1]), Z: float32(ortho[2]), W: float32(handed)}
	}
}

func mbndsBodyEnamelSpec(preset string) (name string, color math3d.Vec4, metallic, roughness float32) {
	switch preset {
	case mbndsMatGrey:
		return "enamel_workshop_grey", mbndsRGB(0.36, 0.39, 0.41), 0.28, 0.44
	case mbndsMatBlue:
		return "enamel_machinery_blue", mbndsRGB(0.14, 0.30, 0.49), 0.32, 0.36
	case mbndsMatRed:
		return "enamel_foundry_red", mbndsRGB(0.55, 0.13, 0.12), 0.30, 0.38
	case mbndsMatStainless:
		return "brushed_stainless_body", mbndsRGB(0.76, 0.78, 0.80), 0.90, 0.28
	case mbndsMatWeathered:
		return "enamel_shop_weathered", mbndsRGB(0.28, 0.34, 0.29), 0.22, 0.68
	default: // green
		return "enamel_machine_green", mbndsRGB(0.18, 0.36, 0.28), 0.30, 0.38
	}
}

func mbndsBuildGeometry(style string, seed int64, openFrac float64, lit bool) mbndsBuilderSet {
	rng := rand.New(rand.NewSource(seed))
	var bs mbndsBuilderSet
	switch style {
	case mbndsStyleMetal:
		mbndsBuildMetal(&bs, rng, openFrac, lit)
	case mbndsStyleSawmill:
		mbndsBuildSawmill(&bs, rng, openFrac, lit)
	default:
		mbndsBuildWoodshop(&bs, rng, openFrac, lit)
	}
	return bs
}

func mbndsBuildScene(opts mbndsOptions) (*scenemodel.Built, mbndsReport, error) {
	cfg, err := mbndsNormalizeOptions(opts)
	if err != nil {
		return nil, mbndsReport{}, err
	}

	bs := mbndsBuildGeometry(cfg.Style, cfg.Seed, cfg.Open, cfg.Lit)
	refMin, refMax := mbndsMeasureBounds(&bs)
	if cfg.Open > 0 {
		refBS := mbndsBuildGeometry(cfg.Style, cfg.Seed, 0, cfg.Lit)
		refMin, refMax = mbndsMeasureBounds(&refBS)
	}
	mbndsGroundAndScale(&bs, refMin, refMax, cfg.Width, cfg.Depth, cfg.Height)

	bodyName, bodyColor, bodyMet, bodyRough := mbndsBodyEnamelSpec(cfg.Material)

	specs := []mbndsMatSpec{
		{
			name:      bodyName,
			builder:   &bs.bodyEnamel,
			color:     bodyColor,
			metallic:  bodyMet,
			roughness: bodyRough,
		},
		{
			name:      "cast_iron_dark",
			builder:   &bs.castIron,
			color:     mbndsRGB(0.17, 0.18, 0.20),
			metallic:  0.74,
			roughness: 0.60,
		},
		{
			name:      "ground_cast_iron_table",
			builder:   &bs.groundSteel,
			color:     mbndsRGB(0.68, 0.70, 0.73),
			metallic:  0.90,
			roughness: 0.24,
		},
		{
			name:      "extruded_aluminum",
			builder:   &bs.aluminum,
			color:     mbndsRGB(0.78, 0.80, 0.83),
			metallic:  0.88,
			roughness: 0.30,
		},
		{
			name:      "black_oxide_steel",
			builder:   &bs.darkSteel,
			color:     mbndsRGB(0.10, 0.11, 0.12),
			metallic:  0.72,
			roughness: 0.50,
		},
		{
			name:      "industrial_rubber",
			builder:   &bs.rubber,
			color:     mbndsRGB(0.08, 0.08, 0.09),
			metallic:  0.02,
			roughness: 0.88,
		},
		{
			name:      "safety_yellow_enamel",
			builder:   &bs.safetyYellow,
			color:     mbndsRGB(0.92, 0.72, 0.08),
			metallic:  0.08,
			roughness: 0.42,
		},
		{
			name:      "tempered_blade_steel",
			builder:   &bs.bladeSteel,
			color:     mbndsRGB(0.56, 0.59, 0.64),
			metallic:  0.95,
			roughness: 0.22,
		},
		{
			name:      "machined_brass",
			builder:   &bs.brass,
			color:     mbndsRGB(0.78, 0.60, 0.24),
			metallic:  0.90,
			roughness: 0.30,
		},
		{
			name:      "worklamp_glow",
			builder:   &bs.lampGlow,
			color:     mbndsRGB(1.00, 0.95, 0.82),
			metallic:  0.0,
			roughness: 0.14,
			emissive:  math3d.Vec3{X: 3.10, Y: 2.80, Z: 2.15},
		},
		{
			name:      "switch_green_glow",
			builder:   &bs.switchGreen,
			color:     mbndsRGB(0.12, 0.88, 0.26),
			metallic:  0.0,
			roughness: 0.22,
			emissive:  math3d.Vec3{X: 0.20, Y: 2.40, Z: 0.45},
		},
		{
			name:      "switch_red_glow",
			builder:   &bs.switchRed,
			color:     mbndsRGB(0.92, 0.12, 0.10),
			metallic:  0.0,
			roughness: 0.24,
			emissive:  math3d.Vec3{X: 2.30, Y: 0.20, Z: 0.15},
		},
		{
			name:      "indicator_off",
			builder:   &bs.indicatorOff,
			color:     mbndsRGB(0.28, 0.29, 0.31),
			metallic:  0.08,
			roughness: 0.32,
		},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		matNames    = make(map[uint32]string)
		totalVerts  int
		totalTris   int
		nextID      uint32
		hasUVs      = true
		hasTangents = true
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	for _, sp := range specs {
		if len(sp.builder.pos) == 0 || len(sp.builder.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sp.builder.pos,
			Normals:   sp.builder.nrm,
			UVs:       sp.builder.uv,
			Indices:   authorwinding.FaceOutward(sp.builder.pos, sp.builder.nrm, sp.builder.idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		mbndsComputeTangents(&mesh)
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}

		mat := scenemodel.Material{
			Name:      sp.name,
			BaseColor: sp.color,
			Metallic:  sp.metallic,
			Roughness: sp.roughness,
			Emissive:  sp.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames[nextID] = sp.name
		usedMats = append(usedMats, sp.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	nodeName := "mesh_bandsaw_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mbndsReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: nodeName,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	scenelod.NameMaterials(built, matNames)

	rep := mbndsReport{
		Style:       cfg.Style,
		Material:    cfg.Material,
		Width:       cfg.Width,
		Depth:       cfg.Depth,
		Height:      cfg.Height,
		Open:        cfg.Open,
		Lit:         cfg.Lit,
		Seed:        cfg.Seed,
		Meshes:      len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return built, rep, nil
}

func mbndsWriteGLB(outPath string, opts mbndsOptions) (mbndsReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return mbndsReport{}, fmt.Errorf("gen mesh bandsaw: output path is empty")
	}
	built, rep, err := mbndsBuildScene(opts)
	if err != nil {
		return mbndsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbndsReport{}, fmt.Errorf("gen mesh bandsaw: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbndsReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mbndsReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}
