package meshwe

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mwldcStyleMIG    = "mig"
	mwldcStyleOxy    = "oxy"
	mwldcStylePlasma = "plasma"

	mwldcMatAuto      = "auto"
	mwldcMatBlue      = "blue"
	mwldcMatRed       = "red"
	mwldcMatSteel     = "steel"
	mwldcMatWeathered = "weathered"
	mwldcMatSciFi     = "scifi"

	mwldcDefaultStyle    = mwldcStyleMIG
	mwldcDefaultMaterial = mwldcMatAuto
	mwldcDefaultSeed     = int64(1)

	mwldcMinLength = 0.45
	mwldcMaxLength = 2.40
	mwldcMinWidth  = 0.30
	mwldcMaxWidth  = 1.40
	mwldcMinHeight = 0.65
	mwldcMaxHeight = 2.00
	mwldcNormalEps = 1e-12
)

type mwldcOptions struct {
	Style    string
	Length   float64
	Width    float64
	Height   float64
	Material string
	Lit      bool
	Helmet   bool
	Seed     int64
}

type mwldcReport struct {
	Output      string         `json:"output,omitempty"`
	Style       string         `json:"style"`
	Length      float64        `json:"length"`
	Width       float64        `json:"width"`
	Height      float64        `json:"height"`
	Material    string         `json:"material"`
	Lit         bool           `json:"lit"`
	Helmet      bool           `json:"helmet"`
	Seed        int64          `json:"seed"`
	Meshes      int            `json:"meshes"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type mwldcResult struct {
	clikit.Result
	mwldcReport
}

func mwldcDefaultDims(style string) (length, width, height float64) {
	switch style {
	case mwldcStyleOxy:
		return 0.66, 0.62, 1.24
	case mwldcStylePlasma:
		return 0.96, 0.56, 1.18
	default: // mig
		return 0.88, 0.48, 1.12
	}
}

func mwldcResolveMaterial(style, mat string) string {
	if mat != mwldcMatAuto && mat != "" {
		return mat
	}
	switch style {
	case mwldcStyleOxy:
		return mwldcMatRed
	case mwldcStylePlasma:
		return mwldcMatSciFi
	default:
		return mwldcMatBlue
	}
}

// mwldcStyles maps the -style values of gen mesh welder that build the workshop MIG/TIG welder cart, twin-tank oxy-acetylene cart and sci-fi plasma-cutter cart kiln gen mesh weldingcart made, before it was merged into welder, to that builder's own style names.
var mwldcStyles = map[string]string{"mig-tig": mwldcStyleMIG, "twin-tank": mwldcStyleOxy, "plasma-cutter": mwldcStylePlasma}

// mwldcOnly are the flags that only those presets read.
var mwldcOnly = []string{"length", "width", "height", "material", "lit"}

// mwldcFlags are those styles' own flags.
type mwldcFlags struct {
	length, width, height float64
	material              string
	lit                   bool
}

func (f *mwldcFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.length, "length", 0, "with -style mig-tig, twin-tank or plasma-cutter, overall cart `length` in metres (0 uses the style default; range [0.45, 2.4])")
	fs.Float64Var(&f.width, "width", 0, "with -style mig-tig, twin-tank or plasma-cutter, overall cart `width` in metres (0 uses the style default; range [0.3, 1.4])")
	fs.Float64Var(&f.height, "height", 0, "with -style mig-tig, twin-tank or plasma-cutter, overall cart `height` in metres (0 uses the style default; range [0.65, 2.0])")
	fs.StringVar(&f.material, "material", mwldcDefaultMaterial, "with -style mig-tig, twin-tank or plasma-cutter, finish `preset`: auto, blue, red, steel, weathered, or scifi")
	fs.BoolVar(&f.lit, "lit", true, "with -style mig-tig, twin-tank or plasma-cutter, light the digital amp readout, power status LEDs and plasma indicators")
}

// mwldcArgs are the welder flags those presets read besides their own.
type mwldcArgs struct {
	preset string
	helmet bool
	seed   int64
	out    string
	asJSON bool
	flags  mwldcFlags
}

// mwldcRun builds -style mig-tig, twin-tank or plasma-cutter; the welder's -helmet and -seed defaults (true and 1) are the cart builder's own.
func mwldcRun(a *clikit.IO, set map[string]bool, v mwldcArgs) error {
	for _, name := range []string{"scale", "cables", "color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	opts := mwldcOptions{
		Style:    mwldcStyles[v.preset],
		Length:   v.flags.length,
		Width:    v.flags.width,
		Height:   v.flags.height,
		Material: v.flags.material,
		Lit:      v.flags.lit,
		Helmet:   v.helmet,
		Seed:     v.seed,
	}
	norm, err := mwldcNormalizeOptions(opts)
	if err != nil {
		return clikit.Usagef("%v", err)
	}

	rep, err := mwldcWriteGLB(v.out, norm)
	if err != nil {
		return err
	}
	rep.Style = v.preset

	doc := mwldcResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshwelder"},
		mwldcReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, mat=%s, %.3gx%.3gx%.3gm, lit=%v, helmet=%v, seed=%d, %d verts, %d tris, mats=%d)\n",
			rep.Output, rep.Style, rep.Material, rep.Length, rep.Width, rep.Height, rep.Lit, rep.Helmet, rep.Seed,
			rep.Vertices, rep.Triangles, len(rep.Materials))
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func mwldcNormalizeOptions(opts mwldcOptions) (mwldcOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mwldcDefaultStyle
	}
	switch style {
	case mwldcStyleMIG, mwldcStyleOxy, mwldcStylePlasma:
	default:
		return mwldcOptions{}, fmt.Errorf("-style must be mig, oxy, or plasma, got %q", opts.Style)
	}

	mat := strings.ToLower(strings.TrimSpace(opts.Material))
	if mat == "" {
		mat = mwldcDefaultMaterial
	}
	switch mat {
	case mwldcMatAuto, mwldcMatBlue, mwldcMatRed, mwldcMatSteel, mwldcMatWeathered, mwldcMatSciFi:
	default:
		return mwldcOptions{}, fmt.Errorf("-material must be auto, blue, red, steel, weathered, or scifi, got %q", opts.Material)
	}
	resolvedMat := mwldcResolveMaterial(style, mat)

	defL, defW, defH := mwldcDefaultDims(style)
	l, w, h := opts.Length, opts.Width, opts.Height

	if math.IsNaN(l) || math.IsInf(l, 0) {
		return mwldcOptions{}, fmt.Errorf("-length must be finite, got %v", opts.Length)
	}
	if l == 0 {
		l = defL
	} else if l < mwldcMinLength || l > mwldcMaxLength {
		return mwldcOptions{}, fmt.Errorf("-length must be in [%g, %g], got %v", mwldcMinLength, mwldcMaxLength, opts.Length)
	}

	if math.IsNaN(w) || math.IsInf(w, 0) {
		return mwldcOptions{}, fmt.Errorf("-width must be finite, got %v", opts.Width)
	}
	if w == 0 {
		w = defW
	} else if w < mwldcMinWidth || w > mwldcMaxWidth {
		return mwldcOptions{}, fmt.Errorf("-width must be in [%g, %g], got %v", mwldcMinWidth, mwldcMaxWidth, opts.Width)
	}

	if math.IsNaN(h) || math.IsInf(h, 0) {
		return mwldcOptions{}, fmt.Errorf("-height must be finite, got %v", opts.Height)
	}
	if h == 0 {
		h = defH
	} else if h < mwldcMinHeight || h > mwldcMaxHeight {
		return mwldcOptions{}, fmt.Errorf("-height must be in [%g, %g], got %v", mwldcMinHeight, mwldcMaxHeight, opts.Height)
	}

	return mwldcOptions{
		Style:    style,
		Length:   l,
		Width:    w,
		Height:   h,
		Material: resolvedMat,
		Lit:      opts.Lit,
		Helmet:   opts.Helmet,
		Seed:     opts.Seed,
	}, nil
}

// mwldcMesh accumulates indexed triangle geometry for a single PBR material slot.
type mwldcMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mwldcBuilderSet struct {
	cartFrame         mwldcMesh // powder-coated or steel cart frame, shelves, uprights, handle
	welderBody        mwldcMesh // MIG/plasma power unit housing & panels
	darkSteel         mwldcMesh // caster forks, axles, retaining chains/straps, louvers, vents
	chromeSteel       mwldcMesh // wheel hubs, regulator stems, bolts, fasteners, push bar
	brass             mwldcMesh // dual-gauge regulators, cylinder valves, Dinse sockets, ground clamp
	copper            mwldcMesh // torch nozzle tip, diffuser, ground clamp contacts
	rubberBlack       mwldcMesh // tires, casters, handle grips, coiled torch cable, bumpers
	cylinderPrimary   mwldcMesh // Argon/CO2 shielding gas bottle, Oxygen tank, or plasma canister
	cylinderSecondary mwldcMesh // Acetylene maroon tank or secondary plasma canister
	hoseRed           mwldcMesh // red acetylene hose / emergency stop / accent line
	hoseGreen         mwldcMesh // green oxygen / shielding gas supply hose
	gaugeFace         mwldcMesh // white/cream pressure gauge dials
	glassVisor        mwldcMesh // dark tinted helmet visor and pressure gauge lenses
	helmetShell       mwldcMesh // welding helmet outer shell & headgear
	emissiveReadout   mwldcMesh // digital amp readout & plasma core strip
	emissiveStatus    mwldcMesh // power / thermal / plasma status indicator LEDs
}

func (bs *mwldcBuilderSet) all() []*mwldcMesh {
	return []*mwldcMesh{
		&bs.cartFrame,
		&bs.welderBody,
		&bs.darkSteel,
		&bs.chromeSteel,
		&bs.brass,
		&bs.copper,
		&bs.rubberBlack,
		&bs.cylinderPrimary,
		&bs.cylinderSecondary,
		&bs.hoseRed,
		&bs.hoseGreen,
		&bs.gaugeFace,
		&bs.glassVisor,
		&bs.helmetShell,
		&bs.emissiveReadout,
		&bs.emissiveStatus,
	}
}

type mwldcMatSpec struct {
	name      string
	builder   *mwldcMesh
	color     math3d.Vec4
	metallic  float32
	roughness float32
	emissive  math3d.Vec3
}

func mwldcSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mwldcRGB(r, g, b float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mwldcSRGBToLinear(r),
		Y: mwldcSRGBToLinear(g),
		Z: mwldcSRGBToLinear(b),
		W: 1,
	}
}

func mwldcVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mwldcVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mwldcVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mwldcVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mwldcVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mwldcVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mwldcVecNorm(a [3]float64) [3]float64 {
	l := mwldcVecLen(a)
	if l < mwldcNormalEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mwldcOrthonormalBasis(dir [3]float64) (u, v, w [3]float64) {
	w = mwldcVecNorm(dir)
	up := [3]float64{0, 1, 0}
	if math.Abs(mwldcVecDot(w, up)) > 0.95 {
		up = [3]float64{1, 0, 0}
	}
	u = mwldcVecNorm(mwldcVecCross(up, w))
	v = mwldcVecNorm(mwldcVecCross(w, u))
	return u, v, w
}

func (m *mwldcMesh) addVertex(p, n [3]float64, u, v float64) uint32 {
	nn := mwldcVecNorm(n)
	id := uint32(len(m.pos))
	m.pos = append(m.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.nrm = append(m.nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (m *mwldcMesh) addTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

func (m *mwldcMesh) addQuad(p0, p1, p2, p3, n [3]float64, u0, v0, u1, v1 float64) {
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func mwldcAddOrientedBox(m *mwldcMesh, center, half, rx, ry, rz [3]float64) {
	if half[0] <= 0 || half[1] <= 0 || half[2] <= 0 {
		return
	}
	rx = mwldcVecNorm(rx)
	ry = mwldcVecNorm(ry)
	rz = mwldcVecNorm(rz)

	pt := func(sx, sy, sz float64) [3]float64 {
		p := center
		p = mwldcVecAdd(p, mwldcVecScale(rx, sx*half[0]))
		p = mwldcVecAdd(p, mwldcVecScale(ry, sy*half[1]))
		p = mwldcVecAdd(p, mwldcVecScale(rz, sz*half[2]))
		return p
	}

	// +Z face
	m.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), rz, 0, 0, 1, 1)
	// -Z face
	m.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mwldcVecScale(rz, -1), 0, 0, 1, 1)
	// +X face
	m.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), rx, 0, 0, 1, 1)
	// -X face
	m.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mwldcVecScale(rx, -1), 0, 0, 1, 1)
	// +Y face
	m.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), ry, 0, 0, 1, 1)
	// -Y face
	m.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mwldcVecScale(ry, -1), 0, 0, 1, 1)
}

func mwldcAddBox(m *mwldcMesh, center, size [3]float64) {
	mwldcAddOrientedBox(
		m,
		center,
		[3]float64{size[0] * 0.5, size[1] * 0.5, size[2] * 0.5},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
	)
}

func mwldcAddCylinder(m *mwldcMesh, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mwldcVecSub(p1, p0)
	length := mwldcVecLen(axis)
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	u, v, w := mwldcOrthonormalBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mwldcVecAdd(mwldcVecScale(u, ca), mwldcVecScale(v, sa))
		nrm := mwldcVecNorm(mwldcVecAdd(radial, mwldcVecScale(w, slope)))

		pos0 := mwldcVecAdd(p0, mwldcVecScale(radial, r0))
		pos1 := mwldcVecAdd(p1, mwldcVecScale(radial, r1))
		ring0[i] = m.addVertex(pos0, nrm, t, 0)
		ring1[i] = m.addVertex(pos1, nrm, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mwldcVecScale(w, -1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mwldcVecAdd(mwldcVecScale(u, ca), mwldcVecScale(v, sa))
			pos := mwldcVecAdd(p0, mwldcVecScale(radial, r0))
			capVerts[i] = m.addVertex(pos, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i+1], capVerts[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := w
		cIdx := m.addVertex(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mwldcVecAdd(mwldcVecScale(u, ca), mwldcVecScale(v, sa))
			pos := mwldcVecAdd(p1, mwldcVecScale(radial, r1))
			capVerts[i] = m.addVertex(pos, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

func mwldcAddDome(m *mwldcMesh, center [3]float64, rx, ry, rz float64, segs, rings int) {
	if rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	if rings < 4 {
		rings = 4
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi * 0.5
		cp, sp := math.Cos(phi), math.Sin(phi)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			lx, ly, lz := cp*ct, sp, cp*st
			pos := [3]float64{
				center[0] + lx*rx,
				center[1] + ly*ry,
				center[2] + lz*rz,
			}
			nrm := mwldcVecNorm([3]float64{lx / rx, ly / ry, lz / rz})
			row[s] = m.addVertex(pos, nrm, u, v)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r][s+1]
			c := grid[r+1][s+1]
			d := grid[r+1][s]
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

func mwldcAddTorus(m *mwldcMesh, center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 {
		return
	}
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	u, v, w := mwldcOrthonormalBasis(axis)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		theta := tu * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := mwldcVecAdd(mwldcVecScale(u, ct), mwldcVecScale(v, st))
		ringCenter := mwldcVecAdd(center, mwldcVecScale(radial, majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			phi := tv * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nrm := mwldcVecNorm(mwldcVecAdd(mwldcVecScale(radial, cp), mwldcVecScale(w, sp)))
			pos := mwldcVecAdd(ringCenter, mwldcVecScale(nrm, minorR))
			row[j] = m.addVertex(pos, nrm, tu, tv)
		}
		grid[i] = row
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

func mwldcAddTubePath(m *mwldcMesh, pts [][3]float64, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	nPts := len(pts)
	tangents := make([][3]float64, nPts)
	for i := 0; i < nPts; i++ {
		var dir [3]float64
		if i == 0 {
			dir = mwldcVecSub(pts[1], pts[0])
		} else if i == nPts-1 {
			dir = mwldcVecSub(pts[nPts-1], pts[nPts-2])
		} else {
			dir = mwldcVecSub(pts[i+1], pts[i-1])
		}
		tangents[i] = mwldcVecNorm(dir)
	}

	uPrev, vPrev, _ := mwldcOrthonormalBasis(tangents[0])
	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		t := tangents[i]
		// Parallel transport frame to avoid twisting.
		uCur := mwldcVecSub(uPrev, mwldcVecScale(t, mwldcVecDot(uPrev, t)))
		if mwldcVecLen(uCur) < 1e-6 {
			uCur, vPrev, _ = mwldcOrthonormalBasis(t)
		} else {
			uCur = mwldcVecNorm(uCur)
			vPrev = mwldcVecNorm(mwldcVecCross(t, uCur))
		}
		uPrev = uCur

		vCoord := float64(i) / float64(nPts-1)
		ring := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := uCoord * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nrm := mwldcVecNorm(mwldcVecAdd(mwldcVecScale(uCur, ca), mwldcVecScale(vPrev, sa)))
			pos := mwldcVecAdd(pts[i], mwldcVecScale(nrm, radius))
			ring[j] = m.addVertex(pos, nrm, uCoord, vCoord)
		}
		rings[i] = ring
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			a := rings[i][j]
			b := rings[i][j+1]
			c := rings[i+1][j+1]
			d := rings[i+1][j]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}

	if capEnds {
		// Start cap
		n0 := mwldcVecScale(tangents[0], -1)
		c0 := m.addVertex(pts[0], n0, 0.5, 0.5)
		for j := 0; j < segs; j++ {
			m.addTri(c0, rings[0][j+1], rings[0][j])
		}
		// End cap
		n1 := tangents[nPts-1]
		c1 := m.addVertex(pts[nPts-1], n1, 0.5, 0.5)
		for j := 0; j < segs; j++ {
			m.addTri(c1, rings[nPts-1][j], rings[nPts-1][j+1])
		}
	}
}

// mwldcAddWheel builds a heavy-duty rolling cart wheel centered at (x, r, z) with axle along X.
func mwldcAddWheel(bs *mwldcBuilderSet, x, r, z, width float64, armored bool) {
	halfW := width * 0.5
	// Rubber tire tread
	mwldcAddCylinder(&bs.rubberBlack, [3]float64{x - halfW, r, z}, [3]float64{x + halfW, r, z}, r, r, 24, true, true)
	// Slightly rounded sidewall shoulder
	mwldcAddTorus(&bs.rubberBlack, [3]float64{x - halfW*0.72, r, z}, [3]float64{1, 0, 0}, r*0.86, r*0.14, 20, 8)
	mwldcAddTorus(&bs.rubberBlack, [3]float64{x + halfW*0.72, r, z}, [3]float64{1, 0, 0}, r*0.86, r*0.14, 20, 8)

	// Steel rim & hub
	rimR := r * 0.58
	rimTarget := &bs.chromeSteel
	if armored {
		rimTarget = &bs.darkSteel
	}
	mwldcAddCylinder(rimTarget, [3]float64{x - halfW*1.04, r, z}, [3]float64{x + halfW*1.04, r, z}, rimR, rimR, 18, true, true)
	mwldcAddCylinder(&bs.chromeSteel, [3]float64{x - halfW*1.16, r, z}, [3]float64{x + halfW*1.16, r, z}, rimR*0.36, rimR*0.36, 12, true, true)

	// Hub lug bolts (outer face)
	sign := 1.0
	if x < 0 {
		sign = -1.0
	}
	boltX0 := x + sign*halfW*1.02
	boltX1 := x + sign*halfW*1.15
	for i := 0; i < 5; i++ {
		ang := float64(i) * 2.0 * math.Pi / 5.0
		by := r + math.Sin(ang)*rimR*0.66
		bz := z + math.Cos(ang)*rimR*0.66
		mwldcAddCylinder(&bs.darkSteel, [3]float64{boltX0, by, bz}, [3]float64{boltX1, by, bz}, r*0.05, r*0.05, 6, true, true)
	}
}

// mwldcAddSwivelCaster builds a front 360-degree swivel caster grounded at y=0, mounting plate at mountY.
func mwldcAddSwivelCaster(bs *mwldcBuilderSet, x, z, mountY, wheelR, wheelW float64, swivelYaw float64) {
	// Top mounting plate
	plateT := 0.008
	plateSize := wheelR * 1.45
	mwldcAddBox(&bs.darkSteel, [3]float64{x, mountY - plateT*0.5, z}, [3]float64{plateSize, plateT, plateSize})

	// Swivel kingpin bearing race
	bearingH := math.Max(0.014, mountY-plateT-wheelR*1.65)
	mwldcAddCylinder(&bs.chromeSteel, [3]float64{x, mountY - plateT - bearingH, z}, [3]float64{x, mountY - plateT, z}, wheelR*0.42, wheelR*0.48, 12, true, true)

	// Offset caster wheel trailing behind kingpin by trailDist
	trailDist := wheelR * 0.45
	cYaw, sYaw := math.Cos(swivelYaw), math.Sin(swivelYaw)
	fwd := [3]float64{sYaw, 0, cYaw}
	right := [3]float64{cYaw, 0, -sYaw}
	up := [3]float64{0, 1, 0}

	axleCenter := [3]float64{x - fwd[0]*trailDist, wheelR, z - fwd[2]*trailDist}
	halfW := wheelW * 0.5
	pL := mwldcVecAdd(axleCenter, mwldcVecScale(right, -halfW))
	pR := mwldcVecAdd(axleCenter, mwldcVecScale(right, halfW))

	// Rubber caster wheel & hub
	mwldcAddCylinder(&bs.rubberBlack, pL, pR, wheelR, wheelR, 18, true, true)
	mwldcAddCylinder(&bs.chromeSteel,
		mwldcVecAdd(axleCenter, mwldcVecScale(right, -halfW*1.12)),
		mwldcVecAdd(axleCenter, mwldcVecScale(right, halfW*1.12)),
		wheelR*0.42, wheelR*0.42, 12, true, true)

	// Fork arms connecting bearing to axle ends
	topY := mountY - plateT - bearingH*0.85
	for _, side := range []float64{-1, 1} {
		forkTop := mwldcVecAdd([3]float64{x, topY, z}, mwldcVecScale(right, side*(halfW+0.008)))
		forkBot := mwldcVecAdd(axleCenter, mwldcVecScale(right, side*(halfW+0.008)))
		mid := mwldcVecScale(mwldcVecAdd(forkTop, forkBot), 0.5)
		dir := mwldcVecSub(forkTop, forkBot)
		forkLen := mwldcVecLen(dir)
		fy := mwldcVecNorm(dir)
		fz := mwldcVecNorm(mwldcVecCross(right, fy))
		mwldcAddOrientedBox(&bs.darkSteel, mid, [3]float64{0.004, forkLen * 0.55, wheelR * 0.28}, right, fy, fz)
	}
	// Axle bolt
	mwldcAddCylinder(&bs.chromeSteel,
		mwldcVecAdd(axleCenter, mwldcVecScale(right, -(halfW+0.015))),
		mwldcVecAdd(axleCenter, mwldcVecScale(right, halfW+0.015)),
		wheelR*0.14, wheelR*0.14, 8, true, true)
	_ = up
}

// mwldcAddGasCylinder builds a high-pressure industrial gas cylinder with domed shoulder, neck collar, brass valve, handwheel, and optional dual-gauge brass regulator.
func mwldcAddGasCylinder(bs *mwldcBuilderSet, tankMesh *mwldcMesh, cx, baseY, cz, radius, bodyH float64, regDirX, regDirZ float64, addRegulator bool) (outletPos [3]float64) {
	// Main cylindrical tank wall
	mwldcAddCylinder(tankMesh, [3]float64{cx, baseY, cz}, [3]float64{cx, baseY + bodyH, cz}, radius, radius, 22, true, false)
	// Base foot ring
	mwldcAddCylinder(&bs.darkSteel, [3]float64{cx, baseY, cz}, [3]float64{cx, baseY + 0.018, cz}, radius*1.02, radius*1.02, 22, true, true)
	// Domed shoulder
	domeH := radius * 1.15
	mwldcAddDome(tankMesh, [3]float64{cx, baseY + bodyH, cz}, radius, domeH, radius, 22, 8)

	// Threaded neck collar
	neckBaseY := baseY + bodyH + domeH*0.86
	neckTopY := neckBaseY + 0.036
	mwldcAddCylinder(&bs.chromeSteel, [3]float64{cx, neckBaseY, cz}, [3]float64{cx, neckTopY, cz}, radius*0.30, radius*0.28, 14, true, true)

	// Brass cylinder valve body
	valveTopY := neckTopY + 0.055
	mwldcAddCylinder(&bs.brass, [3]float64{cx, neckTopY, cz}, [3]float64{cx, valveTopY, cz}, radius*0.18, radius*0.18, 12, true, true)
	// Valve stem & circular handwheel
	wheelY := valveTopY + 0.028
	mwldcAddCylinder(&bs.brass, [3]float64{cx, valveTopY, cz}, [3]float64{cx, wheelY, cz}, radius*0.07, radius*0.07, 10, true, true)
	mwldcAddTorus(&bs.darkSteel, [3]float64{cx, wheelY, cz}, [3]float64{0, 1, 0}, radius*0.36, 0.007, 16, 8)
	// Handwheel spokes
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		p1 := [3]float64{cx + math.Cos(ang)*radius*0.36, wheelY, cz + math.Sin(ang)*radius*0.36}
		mwldcAddCylinder(&bs.darkSteel, [3]float64{cx, wheelY, cz}, p1, 0.004, 0.004, 6, true, true)
	}

	regDir := mwldcVecNorm([3]float64{regDirX, 0, regDirZ})
	valveMidY := neckTopY + 0.028
	if !addRegulator {
		return [3]float64{cx + regDir[0]*radius*0.25, valveMidY, cz + regDir[2]*radius*0.25}
	}

	// Brass dual-gauge pressure regulator extending along regDir
	regStemLen := radius*0.55 + 0.035
	regBodyPos := [3]float64{cx + regDir[0]*regStemLen, valveMidY, cz + regDir[2]*regStemLen}
	mwldcAddCylinder(&bs.brass, [3]float64{cx, valveMidY, cz}, regBodyPos, 0.011, 0.011, 10, true, true)
	// Hex union nut
	mwldcAddCylinder(&bs.brass,
		[3]float64{cx + regDir[0]*regStemLen*0.35, valveMidY, cz + regDir[2]*regStemLen*0.35},
		[3]float64{cx + regDir[0]*regStemLen*0.58, valveMidY, cz + regDir[2]*regStemLen*0.58},
		0.017, 0.017, 6, true, true)

	// Main cylindrical brass regulator diaphragm body
	regSide := mwldcVecNorm(mwldcVecCross([3]float64{0, 1, 0}, regDir))
	mwldcAddCylinder(&bs.brass,
		mwldcVecAdd(regBodyPos, mwldcVecScale(regDir, -0.016)),
		mwldcVecAdd(regBodyPos, mwldcVecScale(regDir, 0.028)),
		0.028, 0.024, 14, true, true)
	// Pressure adjustment T-handle screw
	tPos := mwldcVecAdd(regBodyPos, mwldcVecScale(regDir, 0.056))
	mwldcAddCylinder(&bs.chromeSteel,
		mwldcVecAdd(regBodyPos, mwldcVecScale(regDir, 0.024)),
		tPos, 0.006, 0.006, 8, true, true)
	mwldcAddCylinder(&bs.darkSteel,
		mwldcVecAdd(tPos, mwldcVecScale(regSide, -0.026)),
		mwldcVecAdd(tPos, mwldcVecScale(regSide, 0.026)),
		0.0055, 0.0055, 8, true, true)

	// Twin circular pressure gauges (tank pressure + line flow) angled upward and outward
	gaugeR := 0.026
	for _, gSign := range []float64{-1, 1} {
		gOff := mwldcVecAdd(mwldcVecScale(regSide, gSign*0.036), [3]float64{0, 0.046, 0})
		gCenter := mwldcVecAdd(regBodyPos, gOff)
		// Stem from regulator body to gauge
		mwldcAddCylinder(&bs.brass, regBodyPos, gCenter, 0.006, 0.006, 8, true, true)
		// Brass gauge housing facing regDir
		gBack := mwldcVecAdd(gCenter, mwldcVecScale(regDir, -0.012))
		gFront := mwldcVecAdd(gCenter, mwldcVecScale(regDir, 0.012))
		mwldcAddCylinder(&bs.brass, gBack, gFront, gaugeR, gaugeR, 16, true, true)
		// White gauge dial face
		mwldcAddCylinder(&bs.gaugeFace,
			mwldcVecAdd(gCenter, mwldcVecScale(regDir, 0.011)),
			mwldcVecAdd(gCenter, mwldcVecScale(regDir, 0.014)),
			gaugeR*0.84, gaugeR*0.84, 16, false, true)
		// Tinted bezel rim
		mwldcAddTorus(&bs.chromeSteel, gFront, regDir, gaugeR*0.92, 0.003, 16, 6)
		// Gauge needle
		needleCenter := mwldcVecAdd(gCenter, mwldcVecScale(regDir, 0.0155))
		needleTip := mwldcVecAdd(needleCenter, mwldcVecAdd(mwldcVecScale(regSide, gSign*0.011), [3]float64{0, 0.012, 0}))
		mwldcAddCylinder(&bs.hoseRed, needleCenter, needleTip, 0.0018, 0.0012, 6, true, true)
	}

	// Barbed hose outlet pointing down from regulator body
	outletPos = [3]float64{regBodyPos[0], regBodyPos[1] - 0.042, regBodyPos[2]}
	mwldcAddCylinder(&bs.brass, regBodyPos, outletPos, 0.007, 0.0055, 8, true, true)
	return outletPos
}

// mwldcAddWeldingHelmet places a detailed auto-darkening welding helmet resting on surfaceY at (cx, surfaceY, cz).
func mwldcAddWeldingHelmet(bs *mwldcBuilderSet, cx, surfaceY, cz, yaw, scale float64, scifi, lit bool) {
	if scale <= 0 {
		scale = 1.0
	}
	cY, sY := math.Cos(yaw), math.Sin(yaw)
	rx := [3]float64{cY, 0, -sY}
	ry := [3]float64{0, 1, 0}
	rz := [3]float64{sY, 0, cY}

	local := func(lx, ly, lz float64) [3]float64 {
		p := [3]float64{cx, surfaceY, cz}
		p = mwldcVecAdd(p, mwldcVecScale(rx, lx*scale))
		p = mwldcVecAdd(p, mwldcVecScale(ry, ly*scale))
		p = mwldcVecAdd(p, mwldcVecScale(rz, lz*scale))
		return p
	}

	// Main helmet crown dome (ellipsoidal shell)
	crownW := 0.115 * scale
	crownH := 0.115 * scale
	crownD := 0.135 * scale
	mwldcAddDome(&bs.helmetShell, local(0, 0.135, -0.010), crownW, crownH, crownD, 18, 8)

	// Side cheek plates sloping down to rest cleanly on surfaceY
	for _, side := range []float64{-1, 1} {
		mwldcAddOrientedBox(&bs.helmetShell, local(side*0.108, 0.075, 0.015), [3]float64{0.010 * scale, 0.075 * scale, 0.105 * scale}, rx, ry, rz)
		// Side headgear pivot knobs
		p0 := local(side*0.114, 0.105, -0.015)
		p1 := local(side*0.130, 0.105, -0.015)
		mwldcAddCylinder(&bs.darkSteel, p0, p1, 0.016*scale, 0.014*scale, 10, true, true)
	}

	// Front face shield plate (slightly angled)
	tilt := 0.18
	fy := mwldcVecNorm(mwldcVecAdd(mwldcVecScale(ry, math.Cos(tilt)), mwldcVecScale(rz, -math.Sin(tilt))))
	fz := mwldcVecNorm(mwldcVecAdd(mwldcVecScale(ry, math.Sin(tilt)), mwldcVecScale(rz, math.Cos(tilt))))
	mwldcAddOrientedBox(&bs.helmetShell, local(0, 0.095, 0.112), [3]float64{0.106 * scale, 0.095 * scale, 0.014 * scale}, rx, fy, fz)

	// Chin guard lip
	mwldcAddOrientedBox(&bs.helmetShell, local(0, 0.022, 0.092), [3]float64{0.092 * scale, 0.022 * scale, 0.042 * scale}, rx, ry, rz)

	// Auto-darkening visor frame bezel
	mwldcAddOrientedBox(&bs.darkSteel, local(0, 0.120, 0.123), [3]float64{0.074 * scale, 0.044 * scale, 0.010 * scale}, rx, fy, fz)
	// Dark reflective auto-darkening glass lens
	mwldcAddOrientedBox(&bs.glassVisor, local(0, 0.120, 0.128), [3]float64{0.062 * scale, 0.032 * scale, 0.006 * scale}, rx, fy, fz)

	// Solar cell sensor bar above visor
	mwldcAddOrientedBox(&bs.darkSteel, local(0, 0.168, 0.118), [3]float64{0.056 * scale, 0.011 * scale, 0.008 * scale}, rx, fy, fz)
	if scifi && lit {
		mwldcAddOrientedBox(&bs.emissiveReadout, local(0, 0.184, 0.110), [3]float64{0.052 * scale, 0.005 * scale, 0.008 * scale}, rx, fy, fz)
	}

	// Rear ratchet headgear strap loop
	mwldcAddTorus(&bs.darkSteel, local(0, 0.085, -0.055), ry, 0.085*scale, 0.008*scale, 16, 6)
}

// mwldcAddCoiledCable hangs a multi-turn coiled cable/hose loop on a side hook at (hx, hy, hz).
func mwldcAddCoiledCable(m *mwldcMesh, hx, hy, hz, sideSign, coilR, tubeR float64, turns int, rng *rand.Rand) {
	if turns < 2 {
		turns = 2
	}
	for t := 0; t < turns; t++ {
		xOff := sideSign * (0.018 + float64(t)*(tubeR*2.15))
		jitterR := 1.0 + (rng.Float64()-0.5)*0.08
		r := coilR * jitterR
		// Oval hanging coil stretched vertically under gravity
		segs := 20
		pts := make([][3]float64, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			cy := hy - r*1.12 + math.Cos(ang)*r*1.12
			cz := hz + math.Sin(ang)*r*0.78
			cx := hx + xOff + math.Sin(ang*2.0)*tubeR*0.35
			pts[i] = [3]float64{cx, cy, cz}
		}
		mwldcAddTubePath(m, pts, tubeR, 8, false)
	}
}

// mwldcAddMIGTorch builds an angled MIG/plasma welding gun hanging near (px, py, pz).
func mwldcAddMIGTorch(bs *mwldcBuilderSet, px, py, pz, sideSign float64, plasma, lit bool) {
	// Ergonomic pistol grip handle
	gripTop := [3]float64{px, py, pz}
	gripBot := [3]float64{px + sideSign*0.010, py - 0.125, pz + 0.025}
	mwldcAddCylinder(&bs.rubberBlack, gripBot, gripTop, 0.017, 0.019, 10, true, true)
	// Trigger switch
	mwldcAddBox(&bs.hoseRed, [3]float64{px + sideSign*0.006, py - 0.045, pz + 0.026}, [3]float64{0.010, 0.028, 0.014})

	// Curved swan neck & nozzle
	neckPts := [][3]float64{
		gripTop,
		{px + sideSign*0.008, py + 0.042, pz + 0.032},
		{px + sideSign*0.014, py + 0.068, pz + 0.075},
		{px + sideSign*0.016, py + 0.072, pz + 0.118},
	}
	mwldcAddTubePath(&bs.chromeSteel, neckPts, 0.0075, 8, true)

	// Copper gas diffuser & nozzle shroud
	nozzleBase := neckPts[len(neckPts)-1]
	nozzleTip := [3]float64{nozzleBase[0] + sideSign*0.004, nozzleBase[1] - 0.006, nozzleBase[2] + 0.048}
	mwldcAddCylinder(&bs.copper, nozzleBase, nozzleTip, 0.012, 0.009, 12, true, true)
	if plasma && lit {
		mwldcAddTorus(&bs.emissiveReadout, nozzleTip, [3]float64{0, 0, 1}, 0.0095, 0.0025, 12, 6)
	}
}

// mwldcAddGroundClamp builds a heavy brass/copper alligator ground clamp hanging at (px, py, pz).
func mwldcAddGroundClamp(bs *mwldcBuilderSet, px, py, pz, sideSign float64) {
	// Upper & lower hinged jaws
	mwldcAddBox(&bs.brass, [3]float64{px, py - 0.010, pz + 0.028}, [3]float64{0.018, 0.012, 0.088})
	mwldcAddBox(&bs.brass, [3]float64{px, py - 0.028, pz + 0.028}, [3]float64{0.018, 0.012, 0.088})
	// Copper serrated contact tips
	mwldcAddBox(&bs.copper, [3]float64{px, py - 0.019, pz + 0.068}, [3]float64{0.020, 0.014, 0.020})
	// Spring pivot bolt
	mwldcAddCylinder(&bs.chromeSteel, [3]float64{px - 0.014, py - 0.019, pz + 0.016}, [3]float64{px + 0.014, py - 0.019, pz + 0.016}, 0.006, 0.006, 8, true, true)
	// Rubber handle grips
	mwldcAddBox(&bs.rubberBlack, [3]float64{px + sideSign*0.002, py - 0.005, pz - 0.028}, [3]float64{0.018, 0.014, 0.042})
	mwldcAddBox(&bs.rubberBlack, [3]float64{px + sideSign*0.002, py - 0.033, pz - 0.028}, [3]float64{0.018, 0.014, 0.042})
}

// mwldcBuildMIGCart builds a rolling multi-shelf MIG/TIG wire-feed welder cart with shielding gas cylinder, brass dual-gauge regulator, coiled torch & ground clamp, and optional helmet.
func mwldcBuildMIGCart(bs *mwldcBuilderSet, cfg mwldcOptions, rng *rand.Rand) {
	L, W, H := cfg.Length, cfg.Width, cfg.Height
	halfL := L * 0.5
	halfW := W * 0.5

	// Wheel sizing proportional to cart height/length
	rearWheelR := math.Min(0.115, H*0.105)
	rearWheelW := math.Min(0.042, W*0.095)
	casterWheelR := rearWheelR * 0.44
	casterWheelW := rearWheelW * 0.72

	baseY := rearWheelR * 1.18
	frameT := 0.022
	lipH := 0.032

	// Rear wheels & solid axle (at rear -Z)
	rearAxleZ := -halfL + rearWheelR*1.15
	mwldcAddCylinder(&bs.darkSteel,
		[3]float64{-halfW - rearWheelW*0.45, rearWheelR, rearAxleZ},
		[3]float64{halfW + rearWheelW*0.45, rearWheelR, rearAxleZ},
		0.011, 0.011, 12, true, true)
	mwldcAddWheel(bs, -halfW-rearWheelW*0.35, rearWheelR, rearAxleZ, rearWheelW, false)
	mwldcAddWheel(bs, halfW+rearWheelW*0.35, rearWheelR, rearAxleZ, rearWheelW, false)

	// Axle riser brackets to bottom deck
	for _, sx := range []float64{-1, 1} {
		bx := sx * (halfW - 0.035)
		mwldcAddBox(&bs.darkSteel, [3]float64{bx, (rearWheelR + baseY) * 0.5, rearAxleZ}, [3]float64{0.024, baseY - rearWheelR + 0.02, 0.045})
	}

	// Front swivel casters (at front +Z)
	frontCasterZ := halfL - casterWheelR*2.0
	yawL := (rng.Float64() - 0.5) * 0.45
	yawR := (rng.Float64() - 0.5) * 0.45
	mwldcAddSwivelCaster(bs, -halfW+0.055, frontCasterZ, baseY, casterWheelR, casterWheelW, yawL)
	mwldcAddSwivelCaster(bs, halfW-0.055, frontCasterZ, baseY, casterWheelR, casterWheelW, yawR)

	// Bottom full-length steel deck tray with raised retaining lips
	mwldcAddBox(&bs.cartFrame, [3]float64{0, baseY + frameT*0.5, 0}, [3]float64{W, frameT, L})
	mwldcAddBox(&bs.cartFrame, [3]float64{0, baseY + frameT + lipH*0.5, halfL - 0.010}, [3]float64{W, lipH, 0.018})
	mwldcAddBox(&bs.cartFrame, [3]float64{0, baseY + frameT + lipH*0.5, -halfL + 0.010}, [3]float64{W, lipH, 0.018})
	for _, sx := range []float64{-1, 1} {
		mwldcAddBox(&bs.cartFrame, [3]float64{sx * (halfW - 0.010), baseY + frameT + lipH*0.5, 0}, [3]float64{0.018, lipH, L})
	}

	// Middle consumables/wire-spool shelf (front 62% of cart length, leaving rear open for gas bottle)
	shelfFrontZ := halfL - 0.02
	shelfRearZ := -halfL + L*0.36
	shelfLen := shelfFrontZ - shelfRearZ
	shelfMidZ := (shelfFrontZ + shelfRearZ) * 0.5

	midShelfY := baseY + (H-baseY)*0.34
	mwldcAddBox(&bs.cartFrame, [3]float64{0, midShelfY, shelfMidZ}, [3]float64{W - 0.02, 0.018, shelfLen})
	mwldcAddBox(&bs.cartFrame, [3]float64{0, midShelfY + 0.018, shelfFrontZ - 0.008}, [3]float64{W - 0.02, 0.022, 0.014})

	// Slanted top welder shelf (tilted ~9 deg backward so the welder cabinet angles slightly upward toward the operator)
	topShelfY := baseY + (H-baseY)*0.60
	tiltRad := 9.0 * math.Pi / 180.0
	ct, st := math.Cos(tiltRad), math.Sin(tiltRad)
	sRx := [3]float64{1, 0, 0}
	sRy := [3]float64{0, ct, -st}
	sRz := [3]float64{0, st, ct}
	mwldcAddOrientedBox(&bs.cartFrame, [3]float64{0, topShelfY, shelfMidZ}, [3]float64{(W - 0.02) * 0.5, 0.010, shelfLen * 0.5}, sRx, sRy, sRz)
	// Front & rear retaining lip on slanted shelf
	frontLipPos := mwldcVecAdd([3]float64{0, topShelfY, shelfMidZ}, mwldcVecAdd(mwldcVecScale(sRz, shelfLen*0.5-0.008), mwldcVecScale(sRy, 0.018)))
	mwldcAddOrientedBox(&bs.cartFrame, frontLipPos, [3]float64{(W - 0.02) * 0.5, 0.014, 0.008}, sRx, sRy, sRz)

	// Tubular steel side uprights (front & mid-rear posts)
	postR := 0.013
	for _, sx := range []float64{-1, 1} {
		px := sx * (halfW - 0.022)
		// Front upright
		mwldcAddCylinder(&bs.cartFrame, [3]float64{px, baseY + frameT, shelfFrontZ - 0.022}, [3]float64{px, topShelfY + st*shelfLen*0.45, shelfFrontZ - 0.022}, postR, postR, 10, true, true)
		// Mid upright (also anchors tank cradle)
		mwldcAddCylinder(&bs.cartFrame, [3]float64{px, baseY + frameT, shelfRearZ + 0.018}, [3]float64{px, topShelfY - st*shelfLen*0.42 + 0.14, shelfRearZ + 0.018}, postR, postR, 10, true, true)
		// Diagonal brace
		mwldcAddCylinder(&bs.darkSteel, [3]float64{px, baseY + frameT, shelfRearZ + 0.018}, [3]float64{px, midShelfY, shelfFrontZ - 0.022}, postR*0.72, postR*0.72, 8, true, true)
	}

	// Front ergonomic push handle extending forward & slightly up from top shelf corners
	handleY := topShelfY + st*shelfLen*0.5 + 0.095
	handleZ := shelfFrontZ + 0.115
	handlePts := [][3]float64{
		{-(halfW - 0.022), topShelfY + st*shelfLen*0.44, shelfFrontZ - 0.022},
		{-(halfW - 0.022), handleY, handleZ},
		{halfW - 0.022, handleY, handleZ},
		{halfW - 0.022, topShelfY + st*shelfLen*0.44, shelfFrontZ - 0.022},
	}
	mwldcAddTubePath(&bs.chromeSteel, handlePts, 0.012, 10, true)
	// Knurled rubber grip sleeve on push handle
	mwldcAddCylinder(&bs.rubberBlack,
		[3]float64{-(halfW - 0.075), handleY, handleZ},
		[3]float64{halfW - 0.075, handleY, handleZ},
		0.0165, 0.0165, 12, true, true)

	// MIG/TIG Wire-Feed Welder Power Unit sitting on the slanted top shelf
	wW := (W - 0.08) * 0.88
	wH := math.Min(0.32, (H-topShelfY)*0.72)
	wD := shelfLen * 0.84
	welderCenter := mwldcVecAdd([3]float64{0, topShelfY, shelfMidZ}, mwldcVecScale(sRy, 0.012+wH*0.5))
	mwldcAddOrientedBox(&bs.welderBody, welderCenter, [3]float64{wW * 0.5, wH * 0.5, wD * 0.5}, sRx, sRy, sRz)

	// Top carrying handle on welder power unit
	for _, zOff := range []float64{-wD * 0.24, wD * 0.24} {
		p0 := mwldcVecAdd(welderCenter, mwldcVecAdd(mwldcVecScale(sRy, wH*0.5), mwldcVecScale(sRz, zOff)))
		p1 := mwldcVecAdd(p0, mwldcVecScale(sRy, 0.036))
		mwldcAddCylinder(&bs.darkSteel, p0, p1, 0.008, 0.008, 8, true, true)
	}
	h0 := mwldcVecAdd(welderCenter, mwldcVecAdd(mwldcVecScale(sRy, wH*0.5+0.036), mwldcVecScale(sRz, -wD*0.24)))
	h1 := mwldcVecAdd(welderCenter, mwldcVecAdd(mwldcVecScale(sRy, wH*0.5+0.036), mwldcVecScale(sRz, wD*0.24)))
	mwldcAddCylinder(&bs.rubberBlack, h0, h1, 0.011, 0.011, 10, true, true)

	// Side ventilation louvers on welder housing
	for _, sx := range []float64{-1, 1} {
		for row := 0; row < 5; row++ {
			ly := -wH*0.25 + float64(row)*wH*0.12
			lPos := mwldcVecAdd(welderCenter, mwldcVecAdd(mwldcVecScale(sRx, sx*(wW*0.5+0.003)), mwldcVecScale(sRy, ly)))
			mwldcAddOrientedBox(&bs.darkSteel, lPos, [3]float64{0.004, 0.006, wD * 0.30}, sRx, sRy, sRz)
		}
	}

	// Front control panel bezel (dark recessed faceplate)
	faceCenter := mwldcVecAdd(welderCenter, mwldcVecScale(sRz, wD*0.5+0.004))
	mwldcAddOrientedBox(&bs.darkSteel, faceCenter, [3]float64{wW * 0.44, wH * 0.43, 0.005}, sRx, sRy, sRz)

	// Digital LED Amp/Voltage Readout screen
	readoutPos := mwldcVecAdd(faceCenter, mwldcVecAdd(mwldcVecScale(sRy, wH*0.20), mwldcVecScale(sRz, 0.006)))
	mwldcAddOrientedBox(&bs.emissiveReadout, readoutPos, [3]float64{wW * 0.24, wH * 0.11, 0.004}, sRx, sRy, sRz)

	// Status indicator LEDs (power green + thermal amber)
	for i, xOff := range []float64{-wW * 0.32, wW * 0.32} {
		ledPos := mwldcVecAdd(faceCenter, mwldcVecAdd(mwldcVecScale(sRx, xOff), mwldcVecAdd(mwldcVecScale(sRy, wH*0.20), mwldcVecScale(sRz, 0.006))))
		mwldcAddCylinder(&bs.emissiveStatus, ledPos, mwldcVecAdd(ledPos, mwldcVecScale(sRz, 0.006)), 0.007+float64(i)*0.0005, 0.006, 10, false, true)
	}

	// Rotary Voltage & Wire-Feed Speed Amp Dials
	for _, xOff := range []float64{-wW * 0.20, wW * 0.20} {
		dialBase := mwldcVecAdd(faceCenter, mwldcVecAdd(mwldcVecScale(sRx, xOff), mwldcVecAdd(mwldcVecScale(sRy, -wH*0.03), mwldcVecScale(sRz, 0.004))))
		dialTop := mwldcVecAdd(dialBase, mwldcVecScale(sRz, 0.024))
		mwldcAddCylinder(&bs.rubberBlack, dialBase, dialTop, 0.022, 0.019, 14, true, true)
		mwldcAddCylinder(&bs.chromeSteel, dialTop, mwldcVecAdd(dialTop, mwldcVecScale(sRz, 0.004)), 0.014, 0.014, 14, false, true)
	}

	// Brass Dinse quick-connect torch & ground sockets at lower front panel
	for _, xOff := range []float64{-wW * 0.24, 0, wW * 0.24} {
		sockPos := mwldcVecAdd(faceCenter, mwldcVecAdd(mwldcVecScale(sRx, xOff), mwldcVecAdd(mwldcVecScale(sRy, -wH*0.27), mwldcVecScale(sRz, 0.004))))
		mwldcAddCylinder(&bs.brass, sockPos, mwldcVecAdd(sockPos, mwldcVecScale(sRz, 0.022)), 0.014, 0.013, 12, true, true)
		mwldcAddCylinder(&bs.darkSteel, mwldcVecAdd(sockPos, mwldcVecScale(sRz, 0.020)), mwldcVecAdd(sockPos, mwldcVecScale(sRz, 0.026)), 0.008, 0.008, 10, false, true)
	}

	// Consumables wire spool resting on middle shelf
	spoolR := math.Min(0.095, shelfLen*0.28)
	spoolZ := shelfMidZ - 0.02
	mwldcAddCylinder(&bs.darkSteel, [3]float64{-0.06, midShelfY + 0.01, spoolZ}, [3]float64{-0.06, midShelfY + 0.085, spoolZ}, spoolR, spoolR, 18, true, true)
	mwldcAddCylinder(&bs.copper, [3]float64{-0.06, midShelfY + 0.018, spoolZ}, [3]float64{-0.06, midShelfY + 0.077, spoolZ}, spoolR*0.86, spoolR*0.86, 18, true, true)
	// Consumables tip box next to spool
	mwldcAddBox(&bs.hoseRed, [3]float64{0.09, midShelfY + 0.035, spoolZ + 0.02}, [3]float64{0.11, 0.052, 0.14})

	// Rear High-Pressure Shielding Gas Cylinder (Argon/CO2 bottle)
	tankR := math.Min(W*0.24, L*0.13)
	tankZ := -halfL + tankR + 0.038
	tankBodyH := math.Max(0.45, H-baseY-frameT-tankR*1.15-0.16)
	outletPos := mwldcAddGasCylinder(bs, &bs.cylinderPrimary, 0, baseY+frameT, tankZ, tankR, tankBodyH, 0.15, 1.0, true)

	// Dual steel retaining straps/chains around the shielding gas cylinder
	for _, strapFrac := range []float64{0.34, 0.72} {
		sy := baseY + frameT + tankBodyH*strapFrac
		// Curved rear saddle bracket + front tension chain band
		mwldcAddTorus(&bs.darkSteel, [3]float64{0, sy, tankZ}, [3]float64{0, 1, 0}, tankR+0.007, 0.008, 22, 8)
		for _, sx := range []float64{-1, 1} {
			mwldcAddCylinder(&bs.darkSteel,
				[3]float64{sx * (halfW - 0.022), sy, shelfRearZ + 0.018},
				[3]float64{sx * (tankR + 0.006), sy, tankZ},
				0.007, 0.007, 8, true, true)
		}
	}

	// Green shielding gas hose curving from regulator outlet into rear of welder cabinet
	welderBack := mwldcVecAdd(welderCenter, mwldcVecScale(sRz, -wD*0.5))
	gasHosePts := [][3]float64{
		outletPos,
		{outletPos[0] + 0.03, outletPos[1] - 0.10, outletPos[2] + 0.04},
		{welderBack[0] + 0.05, welderBack[1] + 0.04, (outletPos[2] + welderBack[2]) * 0.5},
		welderBack,
	}
	mwldcAddTubePath(&bs.hoseGreen, gasHosePts, 0.0065, 8, true)

	// Side J-hooks + coiled MIG torch lead (right side +X) and ground clamp cable (left side -X)
	hookY := topShelfY - 0.04
	hookZ := shelfMidZ + 0.02
	for _, sx := range []float64{-1, 1} {
		hx := sx * halfW
		hookPts := [][3]float64{
			{hx - sx*0.01, hookY, hookZ},
			{hx + sx*0.068, hookY, hookZ},
			{hx + sx*0.072, hookY + 0.042, hookZ},
		}
		mwldcAddTubePath(&bs.darkSteel, hookPts, 0.0075, 8, true)
	}
	// Right side: coiled rubber torch cable + hanging MIG welding gun
	mwldcAddCoiledCable(&bs.rubberBlack, halfW, hookY, hookZ, 1.0, 0.135, 0.009, 4, rng)
	mwldcAddMIGTorch(bs, halfW+0.068, hookY-0.06, hookZ+0.08, 1.0, false, cfg.Lit)

	// Left side: coiled ground lead + hanging brass ground clamp
	mwldcAddCoiledCable(&bs.rubberBlack, -halfW, hookY, hookZ, -1.0, 0.115, 0.008, 3, rng)
	mwldcAddGroundClamp(bs, -halfW-0.065, hookY-0.18, hookZ+0.06, -1.0)

	// Optional welding helmet resting on top of welder cabinet
	if cfg.Helmet {
		helmetYaw := (rng.Float64() - 0.5) * 0.35
		helmetSurfaceY := welderCenter[1] + wH*0.5*ct + 0.010
		mwldcAddWeldingHelmet(bs, 0.01, helmetSurfaceY, welderCenter[2]-0.01, helmetYaw, 0.88, false, cfg.Lit)
	}
}

// mwldcBuildOxyCart builds a classic twin-tank oxy-acetylene hand welding cart with spoked rubber wheels, twin cylinders, dual brass regulators, red/green twin hoses, cutting torch, and optional helmet.
func mwldcBuildOxyCart(bs *mwldcBuilderSet, cfg mwldcOptions, rng *rand.Rand) {
	L, W, H := cfg.Length, cfg.Width, cfg.Height
	halfW := W * 0.5

	// Large classic hand-truck wheels on rear axle
	wheelR := math.Min(0.145, H*0.125)
	wheelW := math.Min(0.048, W*0.085)
	basePlateY := 0.026
	plateT := 0.016

	// Base toe plate resting slightly above ground on front stabilizer feet & rear axle
	plateD := math.Min(0.36, L*0.56)
	plateZ := 0.04
	mwldcAddBox(&bs.cartFrame, [3]float64{0, basePlateY + plateT*0.5, plateZ}, [3]float64{W * 0.84, plateT, plateD})
	// Beveled front toe lip
	mwldcAddBox(&bs.cartFrame, [3]float64{0, basePlateY + plateT + 0.014, plateZ + plateD*0.5 - 0.008}, [3]float64{W * 0.84, 0.028, 0.016})
	// Side tank retaining wings on base plate
	for _, sx := range []float64{-1, 1} {
		mwldcAddBox(&bs.cartFrame, [3]float64{sx * (W*0.42 - 0.008), basePlateY + plateT + 0.032, plateZ - 0.02}, [3]float64{0.016, 0.064, plateD * 0.85})
	}

	// Front tubular stabilizer rest feet grounded cleanly at Y = 0
	for _, sx := range []float64{-1, 1} {
		fx := sx * (W * 0.34)
		fz := plateZ + plateD*0.36
		mwldcAddCylinder(&bs.darkSteel, [3]float64{fx, 0.008, fz}, [3]float64{fx, basePlateY, fz}, 0.012, 0.012, 10, true, true)
		mwldcAddCylinder(&bs.rubberBlack, [3]float64{fx, 0, fz}, [3]float64{fx, 0.010, fz}, 0.018, 0.016, 12, true, true)
	}

	// Rear heavy solid-steel axle & twin large rubber wheels
	axleZ := plateZ - plateD*0.5 - wheelR*0.35
	mwldcAddCylinder(&bs.darkSteel,
		[3]float64{-halfW - wheelW*0.35, wheelR, axleZ},
		[3]float64{halfW + wheelW*0.35, wheelR, axleZ},
		0.013, 0.013, 12, true, true)
	mwldcAddWheel(bs, -halfW-wheelW*0.25, wheelR, axleZ, wheelW, false)
	mwldcAddWheel(bs, halfW+wheelW*0.25, wheelR, axleZ, wheelW, false)

	// Gusset brackets joining rear axle to base plate
	for _, sx := range []float64{-1, 1} {
		gx := sx * (W * 0.36)
		mwldcAddCylinder(&bs.cartFrame, [3]float64{gx, wheelR, axleZ}, [3]float64{gx, basePlateY + plateT, plateZ - plateD*0.45}, 0.014, 0.014, 8, true, true)
	}

	// Upright twin tubular frame rails rising to curved dual-grip push handle
	railZ := plateZ - plateD*0.5 + 0.016
	handleTopY := math.Max(0.92, H*0.86)
	railX := W * 0.38
	for _, sx := range []float64{-1, 1} {
		pts := [][3]float64{
			{sx * railX, basePlateY + plateT, railZ},
			{sx * railX, handleTopY * 0.72, railZ - 0.02},
			{sx * railX, handleTopY, railZ - 0.14},
			{sx * railX, handleTopY - 0.03, railZ - 0.24},
		}
		mwldcAddTubePath(&bs.cartFrame, pts, 0.014, 10, true)
		// Rubber push grip on each handle end
		mwldcAddCylinder(&bs.rubberBlack,
			[3]float64{sx * railX, handleTopY - 0.010, railZ - 0.175},
			[3]float64{sx * railX, handleTopY - 0.032, railZ - 0.250},
			0.019, 0.019, 12, true, true)
	}
	// Top & middle horizontal crossbars
	mwldcAddCylinder(&bs.cartFrame, [3]float64{-railX, handleTopY, railZ - 0.14}, [3]float64{railX, handleTopY, railZ - 0.14}, 0.013, 0.013, 10, true, true)
	mwldcAddCylinder(&bs.cartFrame, [3]float64{-railX, handleTopY * 0.56, railZ - 0.015}, [3]float64{railX, handleTopY * 0.56, railZ - 0.015}, 0.013, 0.013, 10, true, true)

	// Welded steel consumables / tip-cleaner tool tray mounted behind the frame rails
	trayY := handleTopY * 0.66
	trayZ := railZ - 0.105
	trayW := railX * 1.92
	mwldcAddBox(&bs.cartFrame, [3]float64{0, trayY, trayZ}, [3]float64{trayW, 0.014, 0.155})
	mwldcAddBox(&bs.cartFrame, [3]float64{0, trayY + 0.024, trayZ - 0.072}, [3]float64{trayW, 0.044, 0.012})
	for _, sx := range []float64{-1, 1} {
		mwldcAddBox(&bs.cartFrame, [3]float64{sx * (trayW*0.5 - 0.006), trayY + 0.024, trayZ}, [3]float64{0.012, 0.044, 0.155})
	}

	// Digital flow/pressure monitor pod on upper crossbar (gives -lit an authentic glowing readout on oxy carts too)
	podCenter := [3]float64{0, handleTopY * 0.80, railZ - 0.065}
	mwldcAddBox(&bs.darkSteel, podCenter, [3]float64{0.13, 0.068, 0.042})
	mwldcAddBox(&bs.emissiveReadout, [3]float64{0, podCenter[1] + 0.006, podCenter[2] - 0.022}, [3]float64{0.088, 0.028, 0.006})
	mwldcAddCylinder(&bs.emissiveStatus, [3]float64{0.044, podCenter[1] - 0.018, podCenter[2] - 0.020}, [3]float64{0.044, podCenter[1] - 0.018, podCenter[2] - 0.026}, 0.006, 0.005, 8, false, true)

	// Twin High-Pressure Gas Cylinders standing side by side on the base plate
	tankBaseY := basePlateY + plateT
	// Left (-X): Tall slender Oxygen cylinder (forest green)
	oxyR := math.Min(W*0.185, plateD*0.36)
	oxyX := -oxyR - 0.018
	oxyBodyH := math.Max(0.55, H-tankBaseY-oxyR*1.15-0.17)
	oxyOut := mwldcAddGasCylinder(bs, &bs.cylinderPrimary, oxyX, tankBaseY, plateZ, oxyR, oxyBodyH, -0.35, 1.0, true)

	// Right (+X): Slightly shorter, wider Acetylene cylinder (maroon red)
	acetR := oxyR * 1.12
	acetX := acetR + 0.018
	acetBodyH := oxyBodyH * 0.78
	acetOut := mwldcAddGasCylinder(bs, &bs.cylinderSecondary, acetX, tankBaseY, plateZ, acetR, acetBodyH, 0.35, 1.0, true)

	// Heavy steel wrap-around retaining strap bar & center wing-nut bolt locking both cylinders
	strapY := tankBaseY + acetBodyH*0.62
	mwldcAddBox(&bs.darkSteel, [3]float64{0, strapY, plateZ + acetR + 0.014}, [3]float64{W * 0.80, 0.032, 0.012})
	for _, sx := range []float64{-1, 1} {
		mwldcAddBox(&bs.darkSteel, [3]float64{sx * (W * 0.40), strapY, (plateZ + acetR + railZ) * 0.5}, [3]float64{0.012, 0.032, (plateZ + acetR) - railZ + 0.02})
	}
	// Center tension T-bolt between the two cylinders
	mwldcAddCylinder(&bs.chromeSteel, [3]float64{0, strapY, railZ}, [3]float64{0, strapY, plateZ + acetR + 0.042}, 0.007, 0.007, 8, true, true)
	mwldcAddBox(&bs.chromeSteel, [3]float64{0, strapY, plateZ + acetR + 0.042}, [3]float64{0.042, 0.012, 0.010})

	// Side hose hanger hook (+X right side)
	hookX := railX + 0.015
	hookY := handleTopY * 0.68
	hookZ := railZ - 0.02
	mwldcAddTubePath(&bs.darkSteel, [][3]float64{
		{railX, hookY, hookZ},
		{hookX + 0.065, hookY, hookZ},
		{hookX + 0.068, hookY + 0.045, hookZ},
	}, 0.008, 8, true)

	// Twin oxy-acetylene hoses (green oxygen & red acetylene) draped from regulators to side hose coil
	mwldcAddTubePath(&bs.hoseGreen, [][3]float64{
		oxyOut,
		{oxyOut[0] + 0.14, oxyOut[1] - 0.12, oxyOut[2] + 0.06},
		{hookX + 0.035, hookY + 0.06, hookZ + 0.06},
		{hookX + 0.035, hookY - 0.02, hookZ},
	}, 0.007, 8, true)
	mwldcAddTubePath(&bs.hoseRed, [][3]float64{
		acetOut,
		{acetOut[0] + 0.08, acetOut[1] - 0.08, acetOut[2] + 0.04},
		{hookX + 0.052, hookY + 0.04, hookZ + 0.04},
		{hookX + 0.052, hookY - 0.02, hookZ},
	}, 0.007, 8, true)

	// Multi-turn coiled twin hoses hanging on the side hook
	mwldcAddCoiledCable(&bs.hoseGreen, hookX, hookY, hookZ, 1.0, 0.14, 0.0075, 3, rng)
	mwldcAddCoiledCable(&bs.hoseRed, hookX+0.042, hookY, hookZ, 1.0, 0.135, 0.0075, 3, rng)

	// Classic brass oxy-acetylene cutting/welding torch hanging beside the hose coil
	torchX := hookX + 0.065
	torchY := hookY - 0.08
	torchZ := hookZ + 0.10
	mwldcAddCylinder(&bs.brass, [3]float64{torchX, torchY - 0.14, torchZ}, [3]float64{torchX, torchY + 0.02, torchZ}, 0.013, 0.013, 12, true, true)
	// Mixing valves (red/green knobs)
	mwldcAddCylinder(&bs.hoseRed, [3]float64{torchX, torchY - 0.12, torchZ - 0.012}, [3]float64{torchX, torchY - 0.12, torchZ - 0.034}, 0.010, 0.010, 10, true, true)
	mwldcAddCylinder(&bs.hoseGreen, [3]float64{torchX, torchY - 0.09, torchZ - 0.012}, [3]float64{torchX, torchY - 0.09, torchZ - 0.034}, 0.010, 0.010, 10, true, true)
	// Twin stainless mixing tubes & angled copper cutting tip
	mwldcAddCylinder(&bs.chromeSteel, [3]float64{torchX, torchY + 0.02, torchZ - 0.005}, [3]float64{torchX, torchY + 0.14, torchZ + 0.015}, 0.005, 0.005, 8, true, true)
	mwldcAddCylinder(&bs.chromeSteel, [3]float64{torchX, torchY + 0.02, torchZ + 0.005}, [3]float64{torchX, torchY + 0.14, torchZ + 0.025}, 0.005, 0.005, 8, true, true)
	mwldcAddCylinder(&bs.copper, [3]float64{torchX, torchY + 0.14, torchZ + 0.020}, [3]float64{torchX, torchY + 0.165, torchZ + 0.068}, 0.0085, 0.0045, 10, true, true)

	// Optional welding helmet resting on the upper tool tray
	if cfg.Helmet {
		helmetYaw := math.Pi + (rng.Float64()-0.5)*0.30
		mwldcAddWeldingHelmet(bs, 0, trayY+0.008, trayZ-0.005, helmetYaw, 0.82, false, cfg.Lit)
	}
}

// mwldcBuildPlasmaCart builds a sci-fi industrial plasma-cutter power cart with armored multi-tier deck, cooling fins, glowing plasma readout & core strip, dual pressurized canisters, and heavy-duty torch.
func mwldcBuildPlasmaCart(bs *mwldcBuilderSet, cfg mwldcOptions, rng *rand.Rand) {
	L, W, H := cfg.Length, cfg.Width, cfg.Height
	halfL := L * 0.5
	halfW := W * 0.5

	rearWheelR := math.Min(0.125, H*0.11)
	rearWheelW := math.Min(0.052, W*0.10)
	casterWheelR := rearWheelR * 0.48
	casterWheelW := rearWheelW * 0.75

	baseY := rearWheelR * 1.15
	frameT := 0.032

	// Heavy armored rear wheels & axle
	rearAxleZ := -halfL + rearWheelR*1.12
	mwldcAddCylinder(&bs.darkSteel,
		[3]float64{-halfW - rearWheelW*0.45, rearWheelR, rearAxleZ},
		[3]float64{halfW + rearWheelW*0.45, rearWheelR, rearAxleZ},
		0.014, 0.014, 12, true, true)
	mwldcAddWheel(bs, -halfW-rearWheelW*0.32, rearWheelR, rearAxleZ, rearWheelW, true)
	mwldcAddWheel(bs, halfW+rearWheelW*0.32, rearWheelR, rearAxleZ, rearWheelW, true)

	// Armored wheel fenders over rear wheels
	for _, sx := range []float64{-1, 1} {
		fx := sx * (halfW + rearWheelW*0.30)
		mwldcAddBox(&bs.darkSteel, [3]float64{fx, rearWheelR*2.0 + 0.020, rearAxleZ}, [3]float64{rearWheelW * 1.25, 0.016, rearWheelR * 1.55})
	}

	// Front heavy-duty swivel casters
	frontCasterZ := halfL - casterWheelR*2.0
	mwldcAddSwivelCaster(bs, -halfW+0.065, frontCasterZ, baseY, casterWheelR, casterWheelW, (rng.Float64()-0.5)*0.4)
	mwldcAddSwivelCaster(bs, halfW-0.065, frontCasterZ, baseY, casterWheelR, casterWheelW, (rng.Float64()-0.5)*0.4)

	// Armored base chassis deck with corner rubber bumpers
	mwldcAddBox(&bs.cartFrame, [3]float64{0, baseY + frameT*0.5, 0}, [3]float64{W, frameT, L})
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mwldcAddBox(&bs.rubberBlack, [3]float64{sx * (halfW + 0.006), baseY + frameT*0.5, sz * (halfL + 0.006)}, [3]float64{0.034, frameT * 1.22, 0.034})
		}
	}

	// Cantilevered angled side stanchions (sci-fi A-frame geometry)
	shelfFrontZ := halfL - 0.04
	shelfRearZ := -halfL + L*0.34
	shelfLen := shelfFrontZ - shelfRearZ
	shelfMidZ := (shelfFrontZ + shelfRearZ) * 0.5
	midShelfY := baseY + (H-baseY)*0.33
	topShelfY := baseY + (H-baseY)*0.58

	for _, sx := range []float64{-1, 1} {
		px := sx * (halfW - 0.022)
		// Heavy angled side armor rail
		pBot := [3]float64{px, baseY + frameT, shelfFrontZ - 0.04}
		pTop := [3]float64{px, topShelfY + 0.04, shelfFrontZ - 0.12}
		mwldcAddCylinder(&bs.cartFrame, pBot, pTop, 0.020, 0.018, 8, true, true)
		// Rear heavy stanchion
		mwldcAddBox(&bs.cartFrame, [3]float64{px, (baseY + topShelfY) * 0.5, shelfRearZ + 0.025}, [3]float64{0.028, topShelfY - baseY + 0.14, 0.046})
		// Side protective rib bar
		mwldcAddBox(&bs.darkSteel, [3]float64{px + sx*0.008, midShelfY + 0.06, shelfMidZ}, [3]float64{0.012, 0.028, shelfLen * 0.92})
	}

	// Middle cooling/capacitor tray
	mwldcAddBox(&bs.darkSteel, [3]float64{0, midShelfY, shelfMidZ}, [3]float64{W - 0.04, 0.022, shelfLen})
	// Twin coolant/capacitor cylinder cells under the top deck
	for _, sx := range []float64{-1, 1} {
		mwldcAddCylinder(&bs.chromeSteel,
			[3]float64{sx * (W * 0.22), midShelfY + 0.055, shelfMidZ - shelfLen*0.32},
			[3]float64{sx * (W * 0.22), midShelfY + 0.055, shelfMidZ + shelfLen*0.32},
			0.045, 0.045, 16, true, true)
		mwldcAddTorus(&bs.emissiveReadout, [3]float64{sx * (W * 0.22), midShelfY + 0.055, shelfMidZ + shelfLen*0.24}, [3]float64{0, 0, 1}, 0.047, 0.005, 16, 6)
	}

	// Slanted armored top plasma-cutter deck
	tiltRad := 11.0 * math.Pi / 180.0
	ct, st := math.Cos(tiltRad), math.Sin(tiltRad)
	sRx := [3]float64{1, 0, 0}
	sRy := [3]float64{0, ct, -st}
	sRz := [3]float64{0, st, ct}
	mwldcAddOrientedBox(&bs.cartFrame, [3]float64{0, topShelfY, shelfMidZ}, [3]float64{(W - 0.02) * 0.5, 0.014, shelfLen * 0.5}, sRx, sRy, sRz)

	// Dual sci-fi angled push handles at front
	handleY := topShelfY + st*shelfLen*0.5 + 0.105
	handleZ := shelfFrontZ + 0.115
	mwldcAddTubePath(&bs.darkSteel, [][3]float64{
		{-(halfW - 0.024), topShelfY + st*shelfLen*0.42, shelfFrontZ - 0.03},
		{-(halfW - 0.024), handleY, handleZ},
		{halfW - 0.024, handleY, handleZ},
		{halfW - 0.024, topShelfY + st*shelfLen*0.42, shelfFrontZ - 0.03},
	}, 0.014, 10, true)
	mwldcAddCylinder(&bs.rubberBlack, [3]float64{-(halfW - 0.08), handleY, handleZ}, [3]float64{halfW - 0.08, handleY, handleZ}, 0.018, 0.018, 12, true, true)

	// High-Output Plasma-Cutter Power Core Unit
	pW := (W - 0.07) * 0.90
	pH := math.Min(0.35, (H-topShelfY)*0.76)
	pD := shelfLen * 0.88
	coreCenter := mwldcVecAdd([3]float64{0, topShelfY, shelfMidZ}, mwldcVecScale(sRy, 0.016+pH*0.5))
	mwldcAddOrientedBox(&bs.welderBody, coreCenter, [3]float64{pW * 0.5, pH * 0.5, pD * 0.5}, sRx, sRy, sRz)

	// Armored top cowling + side heat-sink cooling fins
	topCowl := mwldcVecAdd(coreCenter, mwldcVecScale(sRy, pH*0.5+0.014))
	mwldcAddOrientedBox(&bs.darkSteel, topCowl, [3]float64{pW * 0.42, 0.014, pD * 0.44}, sRx, sRy, sRz)
	for _, sx := range []float64{-1, 1} {
		for fin := 0; fin < 6; fin++ {
			fz := -pD*0.32 + float64(fin)*pD*0.128
			fPos := mwldcVecAdd(coreCenter, mwldcVecAdd(mwldcVecScale(sRx, sx*(pW*0.5+0.008)), mwldcVecScale(sRz, fz)))
			mwldcAddOrientedBox(&bs.darkSteel, fPos, [3]float64{0.009, pH * 0.36, 0.008}, sRx, sRy, sRz)
		}
		// Side glowing plasma power conduit strip
		stripPos := mwldcVecAdd(coreCenter, mwldcVecAdd(mwldcVecScale(sRx, sx*(pW*0.5+0.005)), mwldcVecScale(sRy, pH*0.32)))
		mwldcAddOrientedBox(&bs.emissiveReadout, stripPos, [3]float64{0.004, 0.010, pD * 0.38}, sRx, sRy, sRz)
	}

	// Front plasma telemetry & control faceplate
	faceCenter := mwldcVecAdd(coreCenter, mwldcVecScale(sRz, pD*0.5+0.005))
	mwldcAddOrientedBox(&bs.darkSteel, faceCenter, [3]float64{pW * 0.46, pH * 0.44, 0.006}, sRx, sRy, sRz)
	// Wide glowing digital plasma telemetry display
	dispPos := mwldcVecAdd(faceCenter, mwldcVecAdd(mwldcVecScale(sRy, pH*0.21), mwldcVecScale(sRz, 0.006)))
	mwldcAddOrientedBox(&bs.emissiveReadout, dispPos, [3]float64{pW * 0.32, pH * 0.12, 0.004}, sRx, sRy, sRz)

	// Segmented status LED bar
	for i := -2; i <= 2; i++ {
		ledPos := mwldcVecAdd(faceCenter, mwldcVecAdd(mwldcVecScale(sRx, float64(i)*pW*0.10), mwldcVecAdd(mwldcVecScale(sRy, pH*0.04), mwldcVecScale(sRz, 0.006))))
		mwldcAddOrientedBox(&bs.emissiveStatus, ledPos, [3]float64{0.012, 0.007, 0.004}, sRx, sRy, sRz)
	}

	// Current dial + red emergency-stop mushroom button
	dialPos := mwldcVecAdd(faceCenter, mwldcVecAdd(mwldcVecScale(sRx, -pW*0.22), mwldcVecAdd(mwldcVecScale(sRy, -pH*0.14), mwldcVecScale(sRz, 0.006))))
	mwldcAddCylinder(&bs.chromeSteel, dialPos, mwldcVecAdd(dialPos, mwldcVecScale(sRz, 0.026)), 0.024, 0.021, 14, true, true)
	estopPos := mwldcVecAdd(faceCenter, mwldcVecAdd(mwldcVecScale(sRx, pW*0.24), mwldcVecAdd(mwldcVecScale(sRy, -pH*0.14), mwldcVecScale(sRz, 0.006))))
	mwldcAddCylinder(&bs.hoseRed, estopPos, mwldcVecAdd(estopPos, mwldcVecScale(sRz, 0.024)), 0.020, 0.022, 14, true, true)

	// High-voltage brass plasma torch & work-lead quick-disconnects
	for _, xOff := range []float64{-pW * 0.22, pW * 0.22} {
		sockPos := mwldcVecAdd(faceCenter, mwldcVecAdd(mwldcVecScale(sRx, xOff), mwldcVecAdd(mwldcVecScale(sRy, -pH*0.32), mwldcVecScale(sRz, 0.005))))
		mwldcAddCylinder(&bs.brass, sockPos, mwldcVecAdd(sockPos, mwldcVecScale(sRz, 0.024)), 0.015, 0.014, 12, true, true)
	}

	// Rear twin pressurized plasma-gas / compressed-air canisters with dual-gauge regulator
	canR := math.Min(W*0.19, L*0.115)
	canZ := -halfL + canR + 0.036
	canBodyH := math.Max(0.46, H-baseY-frameT-canR*1.15-0.18)
	outL := mwldcAddGasCylinder(bs, &bs.cylinderPrimary, -canR-0.012, baseY+frameT, canZ, canR, canBodyH, 0.0, 1.0, true)
	outR := mwldcAddGasCylinder(bs, &bs.cylinderSecondary, canR+0.012, baseY+frameT, canZ, canR, canBodyH*0.92, 0.0, 1.0, false)

	// Armored collar clamp securing both rear canisters
	for _, frac := range []float64{0.35, 0.72} {
		sy := baseY + frameT + canBodyH*frac
		mwldcAddBox(&bs.darkSteel, [3]float64{0, sy, canZ + canR + 0.012}, [3]float64{W * 0.86, 0.028, 0.014})
		mwldcAddBox(&bs.darkSteel, [3]float64{0, sy, canZ - canR - 0.012}, [3]float64{W * 0.86, 0.028, 0.014})
	}

	// Braided feed hoses from rear canisters into power core
	coreBack := mwldcVecAdd(coreCenter, mwldcVecScale(sRz, -pD*0.5))
	mwldcAddTubePath(&bs.hoseGreen, [][3]float64{
		outL,
		{outL[0], outL[1] - 0.08, (outL[2] + coreBack[2]) * 0.5},
		mwldcVecAdd(coreBack, mwldcVecScale(sRx, -0.06)),
	}, 0.0075, 8, true)
	mwldcAddTubePath(&bs.hoseRed, [][3]float64{
		outR,
		{outR[0], outR[1] - 0.08, (outR[2] + coreBack[2]) * 0.5},
		mwldcVecAdd(coreBack, mwldcVecScale(sRx, 0.06)),
	}, 0.0075, 8, true)

	// Side armored cable hooks + coiled plasma torch cable & ground clamp
	hookY := topShelfY - 0.02
	hookZ := shelfMidZ + 0.02
	for _, sx := range []float64{-1, 1} {
		hx := sx * halfW
		mwldcAddTubePath(&bs.darkSteel, [][3]float64{
			{hx - sx*0.01, hookY, hookZ},
			{hx + sx*0.072, hookY, hookZ},
			{hx + sx*0.076, hookY + 0.048, hookZ},
		}, 0.009, 8, true)
	}
	mwldcAddCoiledCable(&bs.rubberBlack, halfW, hookY, hookZ, 1.0, 0.145, 0.010, 4, rng)
	mwldcAddMIGTorch(bs, halfW+0.072, hookY-0.06, hookZ+0.08, 1.0, true, cfg.Lit)
	mwldcAddCoiledCable(&bs.rubberBlack, -halfW, hookY, hookZ, -1.0, 0.120, 0.0085, 3, rng)
	mwldcAddGroundClamp(bs, -halfW-0.068, hookY-0.18, hookZ+0.06, -1.0)

	// Optional tactical welding helmet resting on top cowling
	if cfg.Helmet {
		helmetYaw := (rng.Float64() - 0.5) * 0.30
		helmetSurfaceY := topCowl[1] + 0.014*ct
		mwldcAddWeldingHelmet(bs, 0, helmetSurfaceY, topCowl[2]-0.01, helmetYaw, 0.90, true, cfg.Lit)
	}
}

// mwldcGroundAll shifts all accumulated vertices vertically so the minimum Y rests cleanly on y = 0.
func mwldcGroundAll(bs *mwldcBuilderSet) {
	minY := math.Inf(1)
	for _, m := range bs.all() {
		for _, p := range m.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-6 {
		return
	}
	shift := float32(-minY)
	for _, m := range bs.all() {
		for i := range m.pos {
			m.pos[i].Y += shift
		}
	}
}

func mwldcComputeTangents(mesh *render3d.Mesh) {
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
			tan1[idx] = mwldcVecAdd(tan1[idx], sdir)
			tan2[idx] = mwldcVecAdd(tan2[idx], tdir)
		}
	}

	mesh.Tangents = make([]math3d.Vec4, n)
	for i := 0; i < n; i++ {
		nrm := [3]float64{float64(mesh.Normals[i].X), float64(mesh.Normals[i].Y), float64(mesh.Normals[i].Z)}
		t := tan1[i]
		dot := mwldcVecDot(nrm, t)
		ortho := mwldcVecSub(t, mwldcVecScale(nrm, dot))
		if mwldcVecLen(ortho) < 1e-8 {
			u, _, _ := mwldcOrthonormalBasis(nrm)
			mesh.Tangents[i] = math3d.Vec4{X: float32(u[0]), Y: float32(u[1]), Z: float32(u[2]), W: 1}
			continue
		}
		ortho = mwldcVecNorm(ortho)
		handed := 1.0
		if mwldcVecDot(mwldcVecCross(nrm, t), tan2[i]) < 0 {
			handed = -1.0
		}
		mesh.Tangents[i] = math3d.Vec4{X: float32(ortho[0]), Y: float32(ortho[1]), Z: float32(ortho[2]), W: float32(handed)}
	}
}

func mwldcMaterialSpecs(bs *mwldcBuilderSet, cfg mwldcOptions) []mwldcMatSpec {
	var (
		frameColor  math3d.Vec4
		frameMetal  float32 = 0.25
		frameRough  float32 = 0.42
		welderColor math3d.Vec4
		welderMetal float32 = 0.30
		welderRough float32 = 0.36
		helmetColor math3d.Vec4
	)

	switch cfg.Material {
	case mwldcMatRed:
		frameColor = mwldcRGB(0.16, 0.17, 0.19)
		welderColor = mwldcRGB(0.76, 0.12, 0.10)
		helmetColor = mwldcRGB(0.14, 0.14, 0.16)
	case mwldcMatSteel:
		frameColor = mwldcRGB(0.54, 0.57, 0.60)
		frameMetal = 0.82
		frameRough = 0.34
		welderColor = mwldcRGB(0.42, 0.46, 0.50)
		welderMetal = 0.78
		welderRough = 0.38
		helmetColor = mwldcRGB(0.22, 0.24, 0.26)
	case mwldcMatWeathered:
		frameColor = mwldcRGB(0.36, 0.28, 0.22)
		frameMetal = 0.42
		frameRough = 0.78
		welderColor = mwldcRGB(0.24, 0.36, 0.44)
		welderMetal = 0.32
		welderRough = 0.72
		helmetColor = mwldcRGB(0.24, 0.22, 0.20)
	case mwldcMatSciFi:
		frameColor = mwldcRGB(0.20, 0.23, 0.27)
		frameMetal = 0.72
		frameRough = 0.32
		welderColor = mwldcRGB(0.14, 0.22, 0.30)
		welderMetal = 0.68
		welderRough = 0.28
		helmetColor = mwldcRGB(0.18, 0.22, 0.28)
	default: // blue
		frameColor = mwldcRGB(0.15, 0.17, 0.20)
		welderColor = mwldcRGB(0.08, 0.34, 0.74)
		helmetColor = mwldcRGB(0.10, 0.20, 0.36)
	}

	cylPrimaryColor := mwldcRGB(0.10, 0.42, 0.38) // shielding argon/CO2 teal-green
	cylSecondaryColor := mwldcRGB(0.52, 0.10, 0.12)
	if cfg.Style == mwldcStyleOxy {
		cylPrimaryColor = mwldcRGB(0.10, 0.38, 0.16)   // oxygen forest green
		cylSecondaryColor = mwldcRGB(0.48, 0.09, 0.11) // acetylene maroon
	} else if cfg.Style == mwldcStylePlasma {
		cylPrimaryColor = mwldcRGB(0.34, 0.42, 0.50)   // pressurized plasma gas metallic blue-gray
		cylSecondaryColor = mwldcRGB(0.26, 0.30, 0.36) // secondary air canister
	}

	readoutColor := mwldcRGB(0.06, 0.10, 0.12)
	readoutEmissive := math3d.Vec3{}
	statusColor := mwldcRGB(0.14, 0.14, 0.14)
	statusEmissive := math3d.Vec3{}
	if cfg.Lit {
		if cfg.Style == mwldcStylePlasma {
			readoutColor = mwldcRGB(0.16, 0.88, 1.00)
			readoutEmissive = math3d.Vec3{X: 0.35, Y: 2.35, Z: 2.90}
			statusColor = mwldcRGB(1.00, 0.68, 0.12)
			statusEmissive = math3d.Vec3{X: 2.40, Y: 1.35, Z: 0.16}
		} else {
			readoutColor = mwldcRGB(1.00, 0.24, 0.14)
			readoutEmissive = math3d.Vec3{X: 2.50, Y: 0.32, Z: 0.12}
			statusColor = mwldcRGB(0.18, 0.95, 0.32)
			statusEmissive = math3d.Vec3{X: 0.22, Y: 2.20, Z: 0.35}
		}
	}

	return []mwldcMatSpec{
		{name: "cart_frame", builder: &bs.cartFrame, color: frameColor, metallic: frameMetal, roughness: frameRough},
		{name: "welder_body", builder: &bs.welderBody, color: welderColor, metallic: welderMetal, roughness: welderRough},
		{name: "dark_steel", builder: &bs.darkSteel, color: mwldcRGB(0.16, 0.17, 0.19), metallic: 0.78, roughness: 0.44},
		{name: "chrome_steel", builder: &bs.chromeSteel, color: mwldcRGB(0.78, 0.80, 0.83), metallic: 0.94, roughness: 0.18},
		{name: "brass", builder: &bs.brass, color: mwldcRGB(0.82, 0.64, 0.22), metallic: 0.90, roughness: 0.26},
		{name: "copper", builder: &bs.copper, color: mwldcRGB(0.84, 0.44, 0.24), metallic: 0.92, roughness: 0.28},
		{name: "rubber_black", builder: &bs.rubberBlack, color: mwldcRGB(0.08, 0.08, 0.09), metallic: 0.0, roughness: 0.82},
		{name: "cylinder_primary", builder: &bs.cylinderPrimary, color: cylPrimaryColor, metallic: 0.38, roughness: 0.34},
		{name: "cylinder_secondary", builder: &bs.cylinderSecondary, color: cylSecondaryColor, metallic: 0.35, roughness: 0.38},
		{name: "hose_red", builder: &bs.hoseRed, color: mwldcRGB(0.78, 0.12, 0.10), metallic: 0.02, roughness: 0.58},
		{name: "hose_green", builder: &bs.hoseGreen, color: mwldcRGB(0.10, 0.56, 0.24), metallic: 0.02, roughness: 0.58},
		{name: "gauge_face", builder: &bs.gaugeFace, color: mwldcRGB(0.94, 0.93, 0.88), metallic: 0.0, roughness: 0.32},
		{name: "glass_visor", builder: &bs.glassVisor, color: mwldcRGB(0.04, 0.12, 0.08), metallic: 0.15, roughness: 0.08},
		{name: "helmet_shell", builder: &bs.helmetShell, color: helmetColor, metallic: 0.18, roughness: 0.40},
		{name: "emissive_readout", builder: &bs.emissiveReadout, color: readoutColor, metallic: 0.0, roughness: 0.16, emissive: readoutEmissive},
		{name: "emissive_status", builder: &bs.emissiveStatus, color: statusColor, metallic: 0.0, roughness: 0.18, emissive: statusEmissive},
	}
}

func mwldcBuildScene(opts mwldcOptions) (*scenemodel.Built, mwldcReport, error) {
	cfg, err := mwldcNormalizeOptions(opts)
	if err != nil {
		return nil, mwldcReport{}, err
	}

	rng := rand.New(rand.NewSource(cfg.Seed))
	var bs mwldcBuilderSet

	switch cfg.Style {
	case mwldcStyleOxy:
		mwldcBuildOxyCart(&bs, cfg, rng)
	case mwldcStylePlasma:
		mwldcBuildPlasmaCart(&bs, cfg, rng)
	default:
		mwldcBuildMIGCart(&bs, cfg, rng)
	}

	mwldcGroundAll(&bs)

	specs := mwldcMaterialSpecs(&bs, cfg)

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
		mwldcComputeTangents(&mesh)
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

	nodeName := "mesh_weldingcart_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mwldcReport{}, err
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

	rep := mwldcReport{
		Style:       cfg.Style,
		Length:      cfg.Length,
		Width:       cfg.Width,
		Height:      cfg.Height,
		Material:    cfg.Material,
		Lit:         cfg.Lit,
		Helmet:      cfg.Helmet,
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

func mwldcWriteGLB(outPath string, opts mwldcOptions) (mwldcReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return mwldcReport{}, fmt.Errorf("gen mesh welder: output path is empty")
	}
	built, rep, err := mwldcBuildScene(opts)
	if err != nil {
		return mwldcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwldcReport{}, fmt.Errorf("gen mesh welder: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwldcReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mwldcReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}
