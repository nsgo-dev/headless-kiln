package meshbu

import (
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

// mbldzCommand builds the high-drive, forestry and armored styles of kiln gen mesh bulldozer, the models kiln gen mesh bulldozertrack made before it was merged into bulldozer.
var mbldzCommand = &clikit.Command{
	Name:   "meshbulldozer",
	Define: mbldzDefine,
}

const (
	mbldzStyleMining   = "mining"
	mbldzStyleForestry = "forestry"
	mbldzStyleArmored  = "armored"

	mbldzDefaultStyle = mbldzStyleMining
	mbldzDefaultLift  = 0.25
	mbldzDefaultSeed  = int64(1)

	mbldzMinDim    = 0.5
	mbldzMaxWidth  = 30.0
	mbldzMaxDepth  = 30.0
	mbldzMaxHeight = 20.0
	mbldzEps       = 1e-12
)

type mbldzOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lift   float64
	Lit    bool
	Seed   int64
}

type mbldzReport struct {
	Output      string         `json:"output,omitempty"`
	Style       string         `json:"style"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Lift        float64        `json:"lift"`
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

type mbldzResult struct {
	clikit.Result
	mbldzReport
}

func mbldzDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lift    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbldzDefaultStyle, "bulldozer `style`: mining (high-drive heavy crawler with U-blade & 3-shank ripper), forestry (brush-guard sweeps, root-rake blade & towing winch), or armored (military bar-armor cage & track skirts)")
	fs.Float64Var(&width, "width", 0, "target width in `meters` (0 uses style default; range [0.5, 30.0])")
	fs.Float64Var(&depth, "depth", 0, "target depth/length in `meters` (0 uses style default; range [0.5, 30.0])")
	fs.Float64Var(&height, "height", 0, "target height in `meters` (0 uses style default; range [0.5, 20.0])")
	fs.Float64Var(&lift, "lift", mbldzDefaultLift, "blade lift and rear ripper drop `ratio` in [0.0, 1.0]")
	fs.BoolVar(&lit, "lit", true, "enable glowing cab work floodlights and amber roof warning beacon")
	fs.Int64Var(&seed, "seed", mbldzDefaultSeed, "deterministic PRNG `seed` for track shoe and surface micro-variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bulldozer takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bulldozer needs -o <output.glb>")
		}

		opts := mbldzOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lift:   lift,
			Lit:    lit,
			Seed:   seed,
		}
		norm, err := mbldzNormalizeOptions(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		rep, err := mbldzWriteGLB(outPath, norm)
		if err != nil {
			return err
		}

		doc := mbldzResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbulldozer"},
			mbldzReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lift=%.2f, lit=%t, seed=%d, %d verts, %d tris, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lift, rep.Lit, rep.Seed,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbldzNormalizeOptions(opts mbldzOptions) (mbldzOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbldzDefaultStyle
	}
	switch style {
	case mbldzStyleMining, mbldzStyleForestry, mbldzStyleArmored:
	default:
		return mbldzOptions{}, fmt.Errorf("-style must be mining, forestry, or armored, got %q", opts.Style)
	}

	if err := mbldzCheckDim("width", opts.Width, mbldzMaxWidth); err != nil {
		return mbldzOptions{}, err
	}
	if err := mbldzCheckDim("depth", opts.Depth, mbldzMaxDepth); err != nil {
		return mbldzOptions{}, err
	}
	if err := mbldzCheckDim("height", opts.Height, mbldzMaxHeight); err != nil {
		return mbldzOptions{}, err
	}

	if math.IsNaN(opts.Lift) || math.IsInf(opts.Lift, 0) || opts.Lift < 0.0 || opts.Lift > 1.0 {
		return mbldzOptions{}, fmt.Errorf("-lift must be in [0.0, 1.0], got %v", opts.Lift)
	}

	return mbldzOptions{
		Style:  style,
		Width:  opts.Width,
		Depth:  opts.Depth,
		Height: opts.Height,
		Lift:   opts.Lift,
		Lit:    opts.Lit,
		Seed:   opts.Seed,
	}, nil
}

func mbldzCheckDim(name string, v, maxV float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("-%s must be finite, got %v", name, v)
	}
	if v == 0 {
		return nil
	}
	if v < mbldzMinDim || v > maxV {
		return fmt.Errorf("-%s must be 0 or in [%g, %g], got %v", name, mbldzMinDim, maxV, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mbldzRNG struct {
	state uint64
}

func mbldzNewRNG(seed int64) *mbldzRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbldzRNG{state: s}
}

func (r *mbldzRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbldzRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mbldzRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Vector & Geometry Helpers
// -----------------------------------------------------------------------------

type mbldzVec3 [3]float64

func mbldzAdd(a, b mbldzVec3) mbldzVec3 {
	return mbldzVec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mbldzSub(a, b mbldzVec3) mbldzVec3 {
	return mbldzVec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mbldzScale(a mbldzVec3, s float64) mbldzVec3 {
	return mbldzVec3{a[0] * s, a[1] * s, a[2] * s}
}

func mbldzCross(a, b mbldzVec3) mbldzVec3 {
	return mbldzVec3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mbldzLen(a mbldzVec3) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mbldzUnit(a mbldzVec3) mbldzVec3 {
	l := mbldzLen(a)
	if l < mbldzEps {
		return mbldzVec3{0, 1, 0}
	}
	return mbldzVec3{a[0] / l, a[1] / l, a[2] / l}
}

func mbldzV3(v mbldzVec3) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func mbldzNorm3(x, y, z float64) math3d.Vec3 {
	u := mbldzUnit(mbldzVec3{x, y, z})
	return math3d.Vec3{X: float32(u[0]), Y: float32(u[1]), Z: float32(u[2])}
}

func mbldzV2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

// -----------------------------------------------------------------------------
// Geometry Accumulator
// -----------------------------------------------------------------------------

type mbldzMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (m *mbldzMesh) addVertex(p, n mbldzVec3, u, v float64) uint32 {
	id := uint32(len(m.pos))
	m.pos = append(m.pos, mbldzV3(p))
	m.nrm = append(m.nrm, mbldzV3(mbldzUnit(n)))
	m.uv = append(m.uv, mbldzV2(u, v))
	return id
}

func (m *mbldzMesh) addTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

func (m *mbldzMesh) addQuad(p0, p1, p2, p3 mbldzVec3, uvScale float64) {
	e1 := mbldzSub(p1, p0)
	e2 := mbldzSub(p3, p0)
	n := mbldzUnit(mbldzCross(e1, e2))
	uLen := mbldzLen(e1) * uvScale
	vLen := mbldzLen(e2) * uvScale
	if uLen < 1e-5 {
		uLen = 1
	}
	if vLen < 1e-5 {
		vLen = 1
	}
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, uLen, 0)
	i2 := m.addVertex(p2, n, uLen, vLen)
	i3 := m.addVertex(p3, n, 0, vLen)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mbldzMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		mbldzVec3{cx, cy, cz},
		mbldzVec3{1, 0, 0},
		mbldzVec3{0, 1, 0},
		mbldzVec3{0, 0, 1},
		sx*0.5, sy*0.5, sz*0.5,
	)
}

func (m *mbldzMesh) addOrientedBox(center, ax, ay, az mbldzVec3, hx, hy, hz float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	ux := mbldzScale(ax, hx)
	uy := mbldzScale(ay, hy)
	uz := mbldzScale(az, hz)

	c := func(sx, sy, sz float64) mbldzVec3 {
		return mbldzAdd(center, mbldzAdd(mbldzScale(ux, sx), mbldzAdd(mbldzScale(uy, sy), mbldzScale(uz, sz))))
	}

	// +Z face
	m.addQuad(c(-1, -1, 1), c(1, -1, 1), c(1, 1, 1), c(-1, 1, 1), 1.0)
	// -Z face
	m.addQuad(c(1, -1, -1), c(-1, -1, -1), c(-1, 1, -1), c(1, 1, -1), 1.0)
	// +X face
	m.addQuad(c(1, -1, 1), c(1, -1, -1), c(1, 1, -1), c(1, 1, 1), 1.0)
	// -X face
	m.addQuad(c(-1, -1, -1), c(-1, -1, 1), c(-1, 1, 1), c(-1, 1, -1), 1.0)
	// +Y face
	m.addQuad(c(-1, 1, 1), c(1, 1, 1), c(1, 1, -1), c(-1, 1, -1), 1.0)
	// -Y face
	m.addQuad(c(-1, -1, -1), c(1, -1, -1), c(1, -1, 1), c(-1, -1, 1), 1.0)
}

// addBeam creates a rectangular bar from p0 to p1 with cross-section w (along right) x h (along upHint).
func (m *mbldzMesh) addBeam(p0, p1 mbldzVec3, w, h float64, upHint mbldzVec3) {
	d := mbldzSub(p1, p0)
	length := mbldzLen(d)
	if length < 1e-5 {
		return
	}
	az := mbldzScale(d, 1.0/length)
	ax := mbldzCross(upHint, az)
	if mbldzLen(ax) < 1e-5 {
		ax = mbldzCross(mbldzVec3{1, 0, 0}, az)
	}
	ax = mbldzUnit(ax)
	ay := mbldzUnit(mbldzCross(az, ax))
	center := mbldzScale(mbldzAdd(p0, p1), 0.5)
	m.addOrientedBox(center, ax, ay, az, w*0.5, h*0.5, length*0.5)
}

// addCylinder creates a tapered cylinder or tube from p0 (radius r0) to p1 (radius r1).
func (m *mbldzMesh) addCylinder(p0, p1 mbldzVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	d := mbldzSub(p1, p0)
	length := mbldzLen(d)
	if length < 1e-5 {
		return
	}
	axis := mbldzScale(d, 1.0/length)
	ref := mbldzVec3{0, 1, 0}
	if math.Abs(axis[1]) > 0.92 {
		ref = mbldzVec3{1, 0, 0}
	}
	uAxis := mbldzUnit(mbldzCross(ref, axis))
	vAxis := mbldzUnit(mbldzCross(axis, uAxis))

	slope := (r0 - r1) / length

	baseIdx := uint32(len(m.pos))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mbldzAdd(mbldzScale(uAxis, ca), mbldzScale(vAxis, sa))
		n := mbldzUnit(mbldzAdd(radial, mbldzScale(axis, slope)))

		q0 := mbldzAdd(p0, mbldzScale(radial, r0))
		q1 := mbldzAdd(p1, mbldzScale(radial, r1))
		m.addVertex(q0, n, t, 0)
		m.addVertex(q1, n, t, length)
	}

	for i := 0; i < segs; i++ {
		a := baseIdx + uint32(i*2)
		b := a + 1
		c := a + 2
		e := a + 3
		m.addTri(a, c, b)
		m.addTri(b, c, e)
	}

	if cap0 && r0 > 1e-5 {
		n0 := mbldzScale(axis, -1)
		ctr := m.addVertex(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(m.pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbldzAdd(mbldzScale(uAxis, ca), mbldzScale(vAxis, sa))
			q := mbldzAdd(p0, mbldzScale(radial, r0))
			m.addVertex(q, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(ctr, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if cap1 && r1 > 1e-5 {
		n1 := axis
		ctr := m.addVertex(p1, n1, 0.5, 0.5)
		ringStart := uint32(len(m.pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbldzAdd(mbldzScale(uAxis, ca), mbldzScale(vAxis, sa))
			q := mbldzAdd(p1, mbldzScale(radial, r1))
			m.addVertex(q, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(ctr, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// addTaperedPrism creates a 6-sided frustum/trapezoid along Z (rear cross-section to front cross-section).
func (m *mbldzMesh) addTaperedPrism(z0, z1, y0Bot, y0Top, w0Bot, w0Top, y1Bot, y1Top, w1Bot, w1Top float64) {
	p0BL := mbldzVec3{-w0Bot * 0.5, y0Bot, z0}
	p0BR := mbldzVec3{w0Bot * 0.5, y0Bot, z0}
	p0TR := mbldzVec3{w0Top * 0.5, y0Top, z0}
	p0TL := mbldzVec3{-w0Top * 0.5, y0Top, z0}

	p1BL := mbldzVec3{-w1Bot * 0.5, y1Bot, z1}
	p1BR := mbldzVec3{w1Bot * 0.5, y1Bot, z1}
	p1TR := mbldzVec3{w1Top * 0.5, y1Top, z1}
	p1TL := mbldzVec3{-w1Top * 0.5, y1Top, z1}

	// Front (+Z)
	m.addQuad(p1BL, p1BR, p1TR, p1TL, 1.0)
	// Rear (-Z)
	m.addQuad(p0BR, p0BL, p0TL, p0TR, 1.0)
	// Right (+X)
	m.addQuad(p1BR, p0BR, p0TR, p1TR, 1.0)
	// Left (-X)
	m.addQuad(p0BL, p1BL, p1TL, p0TL, 1.0)
	// Top (+Y)
	m.addQuad(p1TL, p1TR, p0TR, p0TL, 1.0)
	// Bottom (-Y)
	m.addQuad(p0BL, p0BR, p1BR, p1BL, 1.0)
}

// -----------------------------------------------------------------------------
// Material Palette
// -----------------------------------------------------------------------------

type mbldzMatSpec struct {
	name      string
	color     math3d.Vec4
	metallic  float32
	roughness float32
	clearcoat float32
	emissive  math3d.Vec3
	mesh      *mbldzMesh
}

type mbldzMatSet struct {
	bodyPaint  *mbldzMesh
	bladeSteel *mbldzMesh
	trackMetal *mbldzMesh
	chrome     *mbldzMesh
	ropsFrame  *mbldzMesh
	cabGlass   *mbldzMesh
	floodLight *mbldzMesh
	beacon     *mbldzMesh
	specs      []mbldzMatSpec
}

func mbldzNewMatSet(cfg mbldzOptions) *mbldzMatSet {
	var bodyCol, bladeCol, ropsCol math3d.Vec4
	var bodyMet, bodyRough, bodyClear float32
	var bladeMet, bladeRough float32

	switch cfg.Style {
	case mbldzStyleMining:
		// Caterpillar heavy industrial yellow paint + forged steel blade
		bodyCol = math3d.Vec4{X: 0.86, Y: 0.61, Z: 0.06, W: 1.0}
		bodyMet, bodyRough, bodyClear = 0.18, 0.42, 0.25
		bladeCol = math3d.Vec4{X: 0.35, Y: 0.36, Z: 0.38, W: 1.0}
		bladeMet, bladeRough = 0.74, 0.44
		ropsCol = math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.12, W: 1.0}
	case mbldzStyleForestry:
		// Forestry heavy safety ochre-orange + dark forged clearing blade
		bodyCol = math3d.Vec4{X: 0.78, Y: 0.39, Z: 0.07, W: 1.0}
		bodyMet, bodyRough, bodyClear = 0.15, 0.48, 0.18
		bladeCol = math3d.Vec4{X: 0.25, Y: 0.27, Z: 0.29, W: 1.0}
		bladeMet, bladeRough = 0.76, 0.46
		ropsCol = math3d.Vec4{X: 0.11, Y: 0.13, Z: 0.12, W: 1.0}
	case mbldzStyleArmored:
		// Military matte desert-tan / olive drab armor
		bodyCol = math3d.Vec4{X: 0.50, Y: 0.47, Z: 0.35, W: 1.0}
		bodyMet, bodyRough, bodyClear = 0.12, 0.72, 0.0
		bladeCol = math3d.Vec4{X: 0.31, Y: 0.33, Z: 0.28, W: 1.0}
		bladeMet, bladeRough = 0.58, 0.58
		ropsCol = math3d.Vec4{X: 0.21, Y: 0.23, Z: 0.19, W: 1.0}
	}

	var floodEmissive, beaconEmissive math3d.Vec3
	floodCol := math3d.Vec4{X: 0.72, Y: 0.74, Z: 0.76, W: 1.0}
	beaconCol := math3d.Vec4{X: 0.78, Y: 0.40, Z: 0.05, W: 1.0}
	if cfg.Lit {
		floodCol = math3d.Vec4{X: 0.98, Y: 0.96, Z: 0.88, W: 1.0}
		floodEmissive = math3d.Vec3{X: 2.35, Y: 2.20, Z: 1.75}
		beaconCol = math3d.Vec4{X: 0.98, Y: 0.54, Z: 0.06, W: 1.0}
		beaconEmissive = math3d.Vec3{X: 2.60, Y: 1.15, Z: 0.08}
	}

	ms := &mbldzMatSet{
		bodyPaint:  &mbldzMesh{},
		bladeSteel: &mbldzMesh{},
		trackMetal: &mbldzMesh{},
		chrome:     &mbldzMesh{},
		ropsFrame:  &mbldzMesh{},
		cabGlass:   &mbldzMesh{},
		floodLight: &mbldzMesh{},
		beacon:     &mbldzMesh{},
	}

	ms.specs = []mbldzMatSpec{
		{name: "body_paint", color: bodyCol, metallic: bodyMet, roughness: bodyRough, clearcoat: bodyClear, mesh: ms.bodyPaint},
		{name: "blade_steel", color: bladeCol, metallic: bladeMet, roughness: bladeRough, mesh: ms.bladeSteel},
		{name: "track_gunmetal", color: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.16, W: 1.0}, metallic: 0.68, roughness: 0.58, mesh: ms.trackMetal},
		{name: "chrome_hydraulic", color: math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.91, W: 1.0}, metallic: 0.95, roughness: 0.14, mesh: ms.chrome},
		{name: "rops_frame", color: ropsCol, metallic: 0.45, roughness: 0.62, mesh: ms.ropsFrame},
		{name: "cab_glass", color: math3d.Vec4{X: 0.08, Y: 0.15, Z: 0.19, W: 1.0}, metallic: 0.10, roughness: 0.08, clearcoat: 0.90, mesh: ms.cabGlass},
		{name: "light_flood", color: floodCol, metallic: 0.05, roughness: 0.18, emissive: floodEmissive, mesh: ms.floodLight},
		{name: "beacon_amber", color: beaconCol, metallic: 0.05, roughness: 0.22, clearcoat: 0.70, emissive: beaconEmissive, mesh: ms.beacon},
	}
	return ms
}

// -----------------------------------------------------------------------------
// Track Undercarriage Builder
// -----------------------------------------------------------------------------

type mbldzTrackLoop struct {
	pts [][2]float64 // (z, y) closed polygon in CCW order (looking from +X)
}

func mbldzBuildTrackUndercarriage(ms *mbldzMatSet, cfg mbldzOptions, rng *mbldzRNG, trackCenterX, trackW, zRear, zFront float64, highDrive bool) {
	shoeThick := 0.075
	grouserH := 0.048
	idlerR := 0.42
	yIdler := shoeThick + grouserH + idlerR

	// Build both left (-1) and right (+1) track assemblies.
	for _, side := range []float64{-1, 1} {
		cx := side * trackCenterX

		var loop mbldzTrackLoop
		var sprocketZ, sprocketY, sprocketR float64

		if highDrive {
			// High-drive elevated sprocket triangular track (D10/D11 & military D9R style)
			sprocketZ = zRear + (zFront-zRear)*0.24
			sprocketY = yIdler + 0.86
			sprocketR = 0.48
			loop.pts = mbldzSampleTriangularLoop(zRear, zFront, yIdler, idlerR, sprocketZ, sprocketY, sprocketR, shoeThick+grouserH)
		} else {
			// Classic long oval crawler track (forestry land-clearing dozer)
			sprocketZ = zRear
			sprocketY = yIdler + 0.06
			sprocketR = 0.46
			loop.pts = mbldzSampleOvalLoop(zRear, zFront, yIdler, idlerR, sprocketR, shoeThick+grouserH)
		}

		// Continuous articulated grouser track shoes around the closed loop.
		mbldzAddTrackShoes(ms.trackMetal, rng, cx, trackW, shoeThick, grouserH, loop.pts)

		// Front and rear idler wheels.
		mbldzAddTrackWheel(ms.trackMetal, ms.bodyPaint, cx, yIdler, zFront, idlerR*0.96, trackW*0.72, 16)
		if highDrive {
			mbldzAddTrackWheel(ms.trackMetal, ms.bodyPaint, cx, yIdler, zRear, idlerR*0.96, trackW*0.72, 16)
			mbldzAddToothedSprocket(ms.trackMetal, ms.bodyPaint, cx, sprocketY, sprocketZ, sprocketR*0.96, trackW*0.64, 14)
		} else {
			mbldzAddToothedSprocket(ms.trackMetal, ms.bodyPaint, cx, sprocketY, sprocketZ, sprocketR*0.96, trackW*0.66, 14)
			// Two upper carrier rollers for oval forestry track.
			for _, f := range []float64{0.32, 0.68} {
				cz := zRear + (zFront-zRear)*f
				cy := yIdler + idlerR - 0.09
				ms.trackMetal.addCylinder(
					mbldzVec3{cx - trackW*0.36, cy, cz},
					mbldzVec3{cx + trackW*0.36, cy, cz},
					0.13, 0.13, 12, true, true,
				)
			}
		}

		// Bottom track rollers (7 rollers along lower track frame).
		rollerCount := 7
		rollerY := shoeThick + grouserH + 0.16
		for i := 0; i < rollerCount; i++ {
			t := float64(i+1) / float64(rollerCount+1)
			rz := zRear + 0.35 + (zFront-zRear-0.70)*t
			ms.trackMetal.addCylinder(
				mbldzVec3{cx - trackW*0.38, rollerY, rz},
				mbldzVec3{cx + trackW*0.38, rollerY, rz},
				0.15, 0.15, 10, true, true,
			)
		}

		// Heavy horizontal track roller frame beam.
		frameLen := (zFront - zRear) * 0.90
		frameZ := (zFront + zRear) * 0.5
		frameY := yIdler + 0.05
		ms.bodyPaint.addBox(cx, frameY, frameZ, trackW*0.60, 0.36, frameLen)
		// Lower rock guard strip along outer roller frame.
		ms.trackMetal.addBox(cx+side*trackW*0.32, rollerY+0.04, frameZ, 0.06, 0.22, frameLen*0.94)

		// Elevated final-drive housing connecting chassis to high sprocket.
		if highDrive {
			ms.bodyPaint.addCylinder(
				mbldzVec3{side * (trackCenterX - trackW*0.58), sprocketY, sprocketZ},
				mbldzVec3{cx - side*trackW*0.20, sprocketY, sprocketZ},
				0.34, 0.30, 14, true, true,
			)
			// Diagonal track frame support strut up to sprocket hub.
			ms.trackMetal.addBeam(
				mbldzVec3{cx, frameY + 0.12, sprocketZ + 0.55},
				mbldzVec3{cx, sprocketY - 0.10, sprocketZ},
				0.20, 0.18, mbldzVec3{0, 1, 0},
			)
		}

		// Outer trunnion ball for front push-arm attachment.
		trunZ := zRear + (zFront-zRear)*0.40
		trunX := cx + side*(trackW*0.36)
		ms.trackMetal.addCylinder(
			mbldzVec3{cx + side*trackW*0.24, frameY, trunZ},
			mbldzVec3{trunX + side*0.18, frameY, trunZ},
			0.14, 0.11, 12, true, true,
		)

		// Armored side track skirts on military combat dozer.
		if cfg.Style == mbldzStyleArmored {
			skirtX := cx + side*(trackW*0.54)
			skirtLen := (zFront - zRear) + 0.72
			ms.bladeSteel.addBox(skirtX, frameY+0.36, frameZ, 0.08, 0.62, skirtLen)
			// Sloped upper glacis over the track skirt.
			ms.bodyPaint.addOrientedBox(
				mbldzVec3{cx + side*(trackW*0.36), frameY + 0.78, frameZ},
				mbldzUnit(mbldzVec3{side * 0.85, 0.52, 0}),
				mbldzUnit(mbldzVec3{-side * 0.52, 0.85, 0}),
				mbldzVec3{0, 0, 1},
				0.26, 0.05, skirtLen*0.49,
			)
			// Vertical reinforcement armor ribs on skirt.
			for r := 0; r < 5; r++ {
				rz := zRear - 0.1 + float64(r)*((zFront-zRear+0.2)/4.0)
				ms.ropsFrame.addBox(skirtX+side*0.05, frameY+0.36, rz, 0.05, 0.54, 0.08)
			}
		}
	}

	// Equalizer bar & pivot shaft connecting left and right track frames beneath chassis.
	ms.trackMetal.addBox(0, yIdler+0.02, zRear+(zFront-zRear)*0.68, trackCenterX*1.75, 0.24, 0.34)
	ms.trackMetal.addCylinder(
		mbldzVec3{-trackCenterX * 0.88, yIdler + 0.08, zRear + (zFront-zRear)*0.22},
		mbldzVec3{trackCenterX * 0.88, yIdler + 0.08, zRear + (zFront-zRear)*0.22},
		0.14, 0.14, 12, true, true,
	)
}

func mbldzSampleTriangularLoop(zRear, zFront, yIdler, idlerR, zSp, ySp, spR, yBase float64) [][2]float64 {
	var pts [][2]float64
	// Bottom run (rear to front)
	const botSteps = 10
	for i := 0; i <= botSteps; i++ {
		t := float64(i) / float64(botSteps)
		pts = append(pts, [2]float64{zRear + (zFront-zRear)*t, yBase})
	}
	// Front idler arc (-pi/2 to +pi/3)
	for i := 1; i <= 6; i++ {
		ang := -math.Pi*0.5 + (math.Pi*0.86)*float64(i)/6.0
		pts = append(pts, [2]float64{zFront + math.Cos(ang)*idlerR, yIdler + math.Sin(ang)*idlerR})
	}
	// Upper-front diagonal to elevated sprocket
	pF := pts[len(pts)-1]
	pSpF := [2]float64{zSp + math.Cos(math.Pi*0.28)*spR, ySp + math.Sin(math.Pi*0.28)*spR}
	for i := 1; i <= 5; i++ {
		t := float64(i) / 5.0
		pts = append(pts, [2]float64{pF[0] + (pSpF[0]-pF[0])*t, pF[1] + (pSpF[1]-pF[1])*t})
	}
	// Sprocket top arc (0.28*pi to 0.85*pi)
	for i := 1; i <= 6; i++ {
		ang := math.Pi*0.28 + (math.Pi*0.57)*float64(i)/6.0
		pts = append(pts, [2]float64{zSp + math.Cos(ang)*spR, ySp + math.Sin(ang)*spR})
	}
	// Upper-rear diagonal down to rear idler
	pSpR := pts[len(pts)-1]
	pR := [2]float64{zRear + math.Cos(math.Pi*0.72)*idlerR, yIdler + math.Sin(math.Pi*0.72)*idlerR}
	for i := 1; i <= 4; i++ {
		t := float64(i) / 4.0
		pts = append(pts, [2]float64{pSpR[0] + (pR[0]-pSpR[0])*t, pSpR[1] + (pR[1]-pSpR[1])*t})
	}
	// Rear idler arc (0.72*pi to 1.5*pi)
	for i := 1; i < 6; i++ {
		ang := math.Pi*0.72 + (math.Pi*0.78)*float64(i)/6.0
		pts = append(pts, [2]float64{zRear + math.Cos(ang)*idlerR, yIdler + math.Sin(ang)*idlerR})
	}
	return pts
}

func mbldzSampleOvalLoop(zRear, zFront, yIdler, idlerR, spR, yBase float64) [][2]float64 {
	var pts [][2]float64
	// Bottom run
	for i := 0; i <= 10; i++ {
		t := float64(i) / 10.0
		pts = append(pts, [2]float64{zRear + (zFront-zRear)*t, yBase})
	}
	// Front arc (-pi/2 to +pi/2)
	for i := 1; i <= 7; i++ {
		ang := -math.Pi*0.5 + math.Pi*float64(i)/7.0
		pts = append(pts, [2]float64{zFront + math.Cos(ang)*idlerR, yIdler + math.Sin(ang)*idlerR})
	}
	// Top run (front to rear)
	yTopFront := yIdler + idlerR
	yTopRear := yIdler + 0.06 + spR
	for i := 1; i <= 9; i++ {
		t := float64(i) / 9.0
		pts = append(pts, [2]float64{zFront + (zRear-zFront)*t, yTopFront + (yTopRear-yTopFront)*t})
	}
	// Rear sprocket arc (+pi/2 to +3*pi/2)
	for i := 1; i < 7; i++ {
		ang := math.Pi*0.5 + math.Pi*float64(i)/7.0
		pts = append(pts, [2]float64{zRear + math.Cos(ang)*spR, yIdler + 0.06 + math.Sin(ang)*spR})
	}
	return pts
}

func mbldzAddTrackShoes(m *mbldzMesh, rng *mbldzRNG, cx, trackW, shoeThick, grouserH float64, loop [][2]float64) {
	n := len(loop)
	if n < 3 {
		return
	}
	// Compute cumulative arc length around closed loop.
	cum := make([]float64, n+1)
	for i := 0; i < n; i++ {
		a := loop[i]
		b := loop[(i+1)%n]
		dz := b[0] - a[0]
		dy := b[1] - a[1]
		cum[i+1] = cum[i] + math.Sqrt(dz*dz+dy*dy)
	}
	totalLen := cum[n]
	if totalLen < 1e-4 {
		return
	}

	shoeCount := int(math.Round(totalLen / 0.26))
	if shoeCount < 24 {
		shoeCount = 24
	}
	shoeLen := (totalLen / float64(shoeCount)) * 0.88

	sampleAt := func(s float64) (pos [2]float64, tangent [2]float64) {
		for s < 0 {
			s += totalLen
		}
		for s >= totalLen {
			s -= totalLen
		}
		seg := 0
		for seg < n-1 && cum[seg+1] < s {
			seg++
		}
		a := loop[seg]
		b := loop[(seg+1)%n]
		segLen := cum[seg+1] - cum[seg]
		t := 0.0
		if segLen > 1e-8 {
			t = (s - cum[seg]) / segLen
		}
		pos = [2]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t}
		dz, dy := b[0]-a[0], b[1]-a[1]
		l := math.Sqrt(dz*dz + dy*dy)
		if l < 1e-8 {
			tangent = [2]float64{1, 0}
		} else {
			tangent = [2]float64{dz / l, dy / l}
		}
		return pos, tangent
	}

	for i := 0; i < shoeCount; i++ {
		s := (float64(i) + 0.5) * (totalLen / float64(shoeCount))
		p, tang := sampleAt(s)
		// Outward normal in (Z, Y) plane for CCW loop: (dy, -dz)
		outZ, outY := tang[1], -tang[0]

		az := mbldzUnit(mbldzVec3{0, tang[1], tang[0]})
		ay := mbldzUnit(mbldzVec3{0, outY, outZ})
		ax := mbldzVec3{1, 0, 0}

		// Subtle deterministic wear jitter per pad (never drops bottom pads below y=0).
		wear := rng.rangeF(-0.004, 0.004)
		padCenter := mbldzVec3{cx, p[1] - outY*(shoeThick*0.5), p[0] - outZ*(shoeThick*0.5)}
		m.addOrientedBox(padCenter, ax, ay, az, trackW*0.5+wear, shoeThick*0.5, shoeLen*0.5)

		// Transverse steel grouser cleat sticking outward from the pad.
		grouserCenter := mbldzVec3{cx, p[1] + outY*(grouserH*0.5), p[0] + outZ*(grouserH*0.5)}
		m.addOrientedBox(grouserCenter, ax, ay, az, trackW*0.49, grouserH*0.5, 0.028)
	}
}

func mbldzAddTrackWheel(metal, paint *mbldzMesh, cx, cy, cz, radius, width float64, segs int) {
	// Outer steel rim
	metal.addCylinder(
		mbldzVec3{cx - width*0.5, cy, cz},
		mbldzVec3{cx + width*0.5, cy, cz},
		radius, radius, segs, true, true,
	)
	// Painted hub boss
	paint.addCylinder(
		mbldzVec3{cx - width*0.56, cy, cz},
		mbldzVec3{cx + width*0.56, cy, cz},
		radius*0.46, radius*0.46, 12, true, true,
	)
}

func mbldzAddToothedSprocket(metal, paint *mbldzMesh, cx, cy, cz, radius, width float64, teeth int) {
	// Core sprocket disc
	metal.addCylinder(
		mbldzVec3{cx - width*0.5, cy, cz},
		mbldzVec3{cx + width*0.5, cy, cz},
		radius*0.86, radius*0.86, 18, true, true,
	)
	// Final-drive painted outer hub cap
	paint.addCylinder(
		mbldzVec3{cx - width*0.60, cy, cz},
		mbldzVec3{cx + width*0.60, cy, cz},
		radius*0.52, radius*0.48, 12, true, true,
	)
	// Radial drive teeth around circumference
	for i := 0; i < teeth; i++ {
		ang := float64(i) / float64(teeth) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rMid := radius * 0.94
		tc := mbldzVec3{cx, cy + sa*rMid, cz + ca*rMid}
		ay := mbldzUnit(mbldzVec3{0, sa, ca})
		az := mbldzUnit(mbldzVec3{0, ca, -sa})
		metal.addOrientedBox(tc, mbldzVec3{1, 0, 0}, ay, az, width*0.42, radius*0.14, 0.045)
	}
}

// -----------------------------------------------------------------------------
// Main Hull, Engine Hood, Radiator & Exhaust Builder
// -----------------------------------------------------------------------------

func mbldzBuildChassisAndHood(ms *mbldzMatSet, cfg mbldzOptions, rng *mbldzRNG, bodyW, zRear, zNose, yBelly float64) (hoodTopY, noseTopY float64) {
	// Heavy armored belly pan & main frame rails.
	chassisLen := zNose - zRear
	chassisZ := (zRear + zNose) * 0.5
	ms.trackMetal.addBox(0, yBelly+0.18, chassisZ, bodyW*0.92, 0.36, chassisLen)

	// Main lower body tub / fenders.
	tubY := yBelly + 0.62
	ms.bodyPaint.addBox(0, tubY, chassisZ-0.12, bodyW, 0.62, chassisLen*0.92)

	// Sloped heavy steel engine hood (from cab firewall z=0.35 forward to radiator nose).
	zHoodRear := 0.25
	zHoodFront := zNose - 0.42
	hoodBotY := tubY + 0.24
	hoodTopY = hoodBotY + 0.96
	noseTopY = hoodTopY - 0.16

	ms.bodyPaint.addTaperedPrism(
		zHoodRear, zHoodFront,
		hoodBotY, hoodTopY, bodyW*0.86, bodyW*0.72,
		hoodBotY, noseTopY, bodyW*0.76, bodyW*0.64,
	)

	// Side engine ventilation louver grilles on both flanks of the hood.
	for _, side := range []float64{-1, 1} {
		for k := 0; k < 5; k++ {
			lz := zHoodRear + 0.32 + float64(k)*0.26
			ly := hoodBotY + 0.42
			ms.ropsFrame.addBox(side*(bodyW*0.40), ly, lz, 0.06, 0.48, 0.14)
		}
		// Boarding steps & fenders on the side of the body tub.
		ms.ropsFrame.addBox(side*(bodyW*0.54), yBelly+0.68, -0.35, 0.16, 0.06, 0.72)
		ms.ropsFrame.addBox(side*(bodyW*0.56), yBelly+0.34, -0.35, 0.14, 0.05, 0.52)
	}

	// Massive front radiator nose housing.
	noseDepth := 0.48
	noseZ := zNose - noseDepth*0.5
	ms.bodyPaint.addBox(0, (hoodBotY+noseTopY)*0.5, noseZ, bodyW*0.78, noseTopY-hoodBotY+0.12, noseDepth)

	// Recessed dark radiator grille with vertical armored louver bars.
	grilleW := bodyW * 0.58
	grilleH := (noseTopY - hoodBotY) * 0.78
	grilleY := hoodBotY + (noseTopY-hoodBotY)*0.48
	ms.ropsFrame.addBox(0, grilleY, zNose+0.01, grilleW, grilleH, 0.06)
	barCount := 7
	for i := 0; i < barCount; i++ {
		bx := -grilleW*0.44 + grilleW*0.88*float64(i)/float64(barCount-1)
		ms.trackMetal.addBox(bx, grilleY, zNose+0.04, 0.045, grilleH*0.92, 0.05)
	}

	// Twin front nose work floodlights.
	for _, side := range []float64{-1, 1} {
		lx := side * (bodyW * 0.32)
		ly := noseTopY - 0.12
		ms.ropsFrame.addBox(lx, ly, zNose+0.02, 0.18, 0.14, 0.12)
		ms.floodLight.addBox(lx, ly, zNose+0.085, 0.14, 0.10, 0.03)
	}

	// Tall vertical chrome exhaust stack with curved muffler tip & rain cap.
	exX := bodyW * 0.24
	exZ := zHoodRear + (zHoodFront-zHoodRear)*0.46
	exBaseY := hoodTopY - 0.08
	exTopY := hoodTopY + 1.08 + rng.rangeF(-0.04, 0.06)
	ms.ropsFrame.addCylinder(
		mbldzVec3{exX, exBaseY, exZ},
		mbldzVec3{exX, exBaseY + 0.52, exZ},
		0.14, 0.14, 12, true, true,
	)
	ms.chrome.addCylinder(
		mbldzVec3{exX, exBaseY + 0.50, exZ},
		mbldzVec3{exX, exTopY, exZ},
		0.085, 0.080, 14, true, true,
	)
	// Angled exhaust tip
	ms.chrome.addCylinder(
		mbldzVec3{exX, exTopY - 0.02, exZ},
		mbldzVec3{exX + 0.12, exTopY + 0.12, exZ + 0.04},
		0.078, 0.074, 12, true, true,
	)

	// Air intake pre-cleaner cyclone cylinder on the opposite side of the hood.
	airX := -bodyW * 0.22
	airZ := zHoodRear + (zHoodFront-zHoodRear)*0.60
	ms.ropsFrame.addCylinder(
		mbldzVec3{airX, exBaseY, airZ},
		mbldzVec3{airX, exBaseY + 0.42, airZ},
		0.075, 0.075, 10, true, true,
	)
	ms.ropsFrame.addCylinder(
		mbldzVec3{airX, exBaseY + 0.40, airZ},
		mbldzVec3{airX, exBaseY + 0.62, airZ},
		0.16, 0.15, 12, true, true,
	)

	// Rear fuel & hydraulic tanks behind the cab.
	ms.bodyPaint.addBox(0, tubY+0.48, zRear+0.36, bodyW*0.96, 0.56, 0.68)
	ms.trackMetal.addCylinder(
		mbldzVec3{bodyW * 0.34, tubY + 0.76, zRear + 0.36},
		mbldzVec3{bodyW * 0.34, tubY + 0.86, zRear + 0.36},
		0.08, 0.08, 10, true, true,
	)

	return hoodTopY, noseTopY
}

// -----------------------------------------------------------------------------
// Operator Cab, ROPS, Brush Sweeps & Slatted Bar-Armor Builder
// -----------------------------------------------------------------------------

func mbldzBuildCabAndROPS(ms *mbldzMatSet, cfg mbldzOptions, bodyW, zRear, zNose, yFloor, noseTopY float64) {
	cabW := bodyW * 0.82
	cabH := 1.42
	cabZRear := zRear + 0.72
	cabZFront := 0.26
	cabZMid := (cabZRear + cabZFront) * 0.5
	cabDepth := cabZFront - cabZRear
	roofY := yFloor + cabH

	// Cab lower steel skirt / console base.
	ms.bodyPaint.addBox(0, yFloor+0.24, cabZMid, cabW, 0.48, cabDepth)

	// Recessed tinted armored glass core.
	glassH := cabH - 0.54
	glassY := yFloor + 0.48 + glassH*0.5
	ms.cabGlass.addBox(0, glassY, cabZMid, cabW*0.92, glassH, cabDepth*0.90)

	// Heavy corner cab pillars.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (cabW * 0.48)
			pz := cabZMid + sz*(cabDepth*0.47)
			ms.ropsFrame.addBox(px, yFloor+cabH*0.5, pz, 0.11, cabH, 0.11)
		}
	}

	// Cab roof cap.
	ms.bodyPaint.addBox(0, roofY+0.08, cabZMid, cabW*1.06, 0.16, cabDepth*1.06)

	// External 4-post heavy ROPS roll-over canopy frame.
	ropsW := bodyW * 0.94
	ropsRoofY := roofY + 0.24
	for _, sx := range []float64{-1, 1} {
		// Rear heavy ROPS pillars
		ms.ropsFrame.addBeam(
			mbldzVec3{sx * ropsW * 0.5, yFloor - 0.15, cabZRear - 0.08},
			mbldzVec3{sx * ropsW * 0.48, ropsRoofY, cabZRear - 0.04},
			0.14, 0.14, mbldzVec3{0, 0, 1},
		)
		// Front ROPS pillars
		ms.ropsFrame.addBeam(
			mbldzVec3{sx * ropsW * 0.5, yFloor - 0.15, cabZFront + 0.04},
			mbldzVec3{sx * ropsW * 0.48, ropsRoofY, cabZFront + 0.02},
			0.13, 0.13, mbldzVec3{0, 0, 1},
		)
		// Longitudinal ROPS roof rails
		ms.ropsFrame.addBeam(
			mbldzVec3{sx * ropsW * 0.48, ropsRoofY, cabZRear - 0.14},
			mbldzVec3{sx * ropsW * 0.48, ropsRoofY, cabZFront + 0.22},
			0.14, 0.14, mbldzVec3{0, 1, 0},
		)
	}
	// ROPS roof overhang canopy plate.
	ms.bodyPaint.addBox(0, ropsRoofY+0.06, cabZMid+0.04, ropsW*1.04, 0.10, cabDepth+0.42)

	// Roof-mounted work floodlights (2 front, 2 rear).
	for _, sx := range []float64{-1, 1} {
		lx := sx * (ropsW * 0.34)
		// Front floodlight
		ms.ropsFrame.addBox(lx, ropsRoofY+0.15, cabZFront+0.16, 0.18, 0.12, 0.12)
		ms.floodLight.addBox(lx, ropsRoofY+0.15, cabZFront+0.23, 0.14, 0.09, 0.03)
		// Rear floodlight
		ms.ropsFrame.addBox(lx, ropsRoofY+0.15, cabZRear-0.08, 0.18, 0.12, 0.12)
		ms.floodLight.addBox(lx, ropsRoofY+0.15, cabZRear-0.15, 0.14, 0.09, 0.03)
	}

	// Amber warning beacon on roof pedestal.
	beaconBaseY := ropsRoofY + 0.11
	beaconZ := cabZMid - 0.18
	ms.ropsFrame.addCylinder(
		mbldzVec3{0, beaconBaseY, beaconZ},
		mbldzVec3{0, beaconBaseY + 0.14, beaconZ},
		0.08, 0.07, 12, true, true,
	)
	ms.beacon.addCylinder(
		mbldzVec3{0, beaconBaseY + 0.14, beaconZ},
		mbldzVec3{0, beaconBaseY + 0.34, beaconZ},
		0.09, 0.075, 14, true, true,
	)

	// Style-specific cab superstructure & armor.
	switch cfg.Style {
	case mbldzStyleMining:
		// Roof heavy-duty HVAC condenser housing.
		ms.bodyPaint.addBox(0, ropsRoofY+0.22, cabZMid+0.14, cabW*0.56, 0.22, 0.56)
		ms.ropsFrame.addBox(0, ropsRoofY+0.22, cabZMid+0.43, cabW*0.44, 0.16, 0.04)

	case mbldzStyleForestry:
		// Heavy steel brush-guard cab sweeps extending from front radiator nose to roof corners.
		for _, sx := range []float64{-1, 1} {
			pNose := mbldzVec3{sx * (bodyW * 0.42), noseTopY + 0.02, zNose - 0.08}
			pMid := mbldzVec3{sx * (bodyW * 0.46), ropsRoofY - 0.10, cabZFront + 0.55}
			pRoof := mbldzVec3{sx * (ropsW * 0.48), ropsRoofY + 0.06, cabZFront + 0.18}
			pBack := mbldzVec3{sx * (ropsW * 0.48), ropsRoofY + 0.06, cabZRear - 0.14}

			ms.ropsFrame.addCylinder(pNose, pMid, 0.065, 0.065, 10, true, true)
			ms.ropsFrame.addCylinder(pMid, pRoof, 0.065, 0.065, 10, true, true)
			ms.ropsFrame.addCylinder(pRoof, pBack, 0.065, 0.065, 10, true, true)

			// Vertical limb-riser support strut from nose corner to main frame.
			ms.ropsFrame.addCylinder(
				mbldzVec3{sx * (bodyW * 0.42), noseTopY - 0.58, zNose - 0.08},
				pNose,
				0.055, 0.055, 10, true, true,
			)

			// Side cab window protective steel mesh bars.
			for b := 0; b < 4; b++ {
				by := yFloor + 0.58 + float64(b)*0.22
				ms.ropsFrame.addBox(sx*(cabW*0.52), by, cabZMid, 0.035, 0.035, cabDepth*0.86)
			}
		}
		// Front & rear brush-guard crossbars.
		ms.ropsFrame.addCylinder(
			mbldzVec3{-bodyW * 0.42, noseTopY + 0.02, zNose - 0.08},
			mbldzVec3{bodyW * 0.42, noseTopY + 0.02, zNose - 0.08},
			0.055, 0.055, 10, true, true,
		)
		for b := 0; b < 4; b++ {
			by := yFloor + 0.58 + float64(b)*0.22
			ms.ropsFrame.addBox(0, by, cabZRear-0.12, cabW*0.92, 0.035, 0.035)
		}

	case mbldzStyleArmored:
		// Slatted bar-armor (RPG/cage) cab enclosure surrounding all four sides.
		cageW := ropsW + 0.34
		cageZFront := cabZFront + 0.28
		cageZRear := cabZRear - 0.24
		cageZMid := (cageZFront + cageZRear) * 0.5
		cageDepth := cageZFront - cageZRear
		slatLevels := 6

		for s := 0; s < slatLevels; s++ {
			sy := yFloor + 0.38 + float64(s)*0.20
			// Left and right longitudinal slats
			for _, sx := range []float64{-1, 1} {
				ms.ropsFrame.addBox(sx*(cageW*0.5), sy, cageZMid, 0.04, 0.045, cageDepth)
			}
			// Front and rear transverse slats
			ms.ropsFrame.addBox(0, sy, cageZFront, cageW, 0.045, 0.04)
			ms.ropsFrame.addBox(0, sy, cageZRear, cageW, 0.045, 0.04)
		}
		// Vertical cage corner and standoff posts
		for _, sx := range []float64{-1, 1} {
			for _, pz := range []float64{cageZRear, cageZMid, cageZFront} {
				ms.ropsFrame.addBox(sx*(cageW*0.5), yFloor+0.88, pz, 0.055, 1.12, 0.055)
			}
		}
		// Armored roof commander hatch cupola
		ms.bodyPaint.addCylinder(
			mbldzVec3{0, ropsRoofY + 0.10, cabZMid + 0.14},
			mbldzVec3{0, ropsRoofY + 0.28, cabZMid + 0.14},
			0.38, 0.36, 12, true, true,
		)
		// Twin military whip radio antennas at rear roof corners
		for _, sx := range []float64{-1, 1} {
			ms.trackMetal.addCylinder(
				mbldzVec3{sx * (ropsW * 0.44), ropsRoofY + 0.10, cabZRear - 0.12},
				mbldzVec3{sx * (ropsW * 0.44), ropsRoofY + 1.18, cabZRear - 0.26},
				0.022, 0.008, 8, true, true,
			)
		}
	}
}

// -----------------------------------------------------------------------------
// Front Curved Dozer Blade, Push-Arms & Twin Hydraulic Lift Cylinders
// -----------------------------------------------------------------------------

func mbldzBuildDozerBlade(ms *mbldzMatSet, cfg mbldzOptions, trackCenterX, trackW, bodyW, zRear, zFront, zNose, noseTopY float64) {
	bladeW := trackCenterX*2.0 + trackW + 0.92
	bladeH := 1.48
	if cfg.Style == mbldzStyleMining {
		bladeW += 0.36
		bladeH = 1.66
	} else if cfg.Style == mbldzStyleForestry {
		bladeH = 1.38
	}

	// Blade vertical lift driven by -lift in [0, 1].
	// Keep resting clearance >= 0.04 so track grousers stay grounded at y=0.
	bladeBaseY := 0.05 + cfg.Lift*0.72
	bladeZ := zNose + 1.12
	bladePitch := cfg.Lift * 0.14 // Slight upward pitch as blade lifts

	// Build curved concave moldboard profile (sampled vertically in 7 strips).
	const vSteps = 7
	const thick = 0.11
	centerW := bladeW * 0.68
	wingW := (bladeW - centerW) * 0.5
	wingSweepZ := 0.34
	if cfg.Style == mbldzStyleMining {
		wingSweepZ = 0.48 // Deep U-blade wings
	} else if cfg.Style == mbldzStyleForestry {
		wingSweepZ = 0.22
	}

	// Helper to compute curved blade point in local coordinates (x across width, t in [0,1] bottom to top).
	bladePt := func(x, t, backOffset float64) mbldzVec3 {
		// Concave C-curve along Z: deepest at middle (t=0.5), curling forward at top & bottom.
		curveZ := -math.Sin(t*math.Pi) * 0.32
		// Forward-angled U-blade wing offset beyond centerW/2.
		ax := math.Abs(x)
		wingZ := 0.0
		if ax > centerW*0.5 {
			f := (ax - centerW*0.5) / wingW
			wingZ = f * wingSweepZ
		}
		ly := t * bladeH
		lz := curveZ + wingZ - backOffset

		// Apply slight lift pitch around bottom edge.
		cp, sp := math.Cos(bladePitch), math.Sin(bladePitch)
		ry := ly*cp + lz*sp
		rz := -ly*sp + lz*cp
		return mbldzVec3{x, bladeBaseY + ry, bladeZ + rz}
	}

	// Horizontal stations across blade width: left wing, center, right wing.
	xs := []float64{-bladeW * 0.5, -centerW * 0.5, 0, centerW * 0.5, bladeW * 0.5}
	for xi := 0; xi < len(xs)-1; xi++ {
		x0, x1 := xs[xi], xs[xi+1]
		for vi := 0; vi < vSteps; vi++ {
			t0 := float64(vi) / float64(vSteps)
			t1 := float64(vi+1) / float64(vSteps)

			// Front concave working steel face
			f00 := bladePt(x0, t0, 0)
			f10 := bladePt(x1, t0, 0)
			f11 := bladePt(x1, t1, 0)
			f01 := bladePt(x0, t1, 0)
			ms.bladeSteel.addQuad(f00, f10, f11, f01, 0.8)

			// Back painted heavy steel skin
			b00 := bladePt(x0, t0, thick)
			b10 := bladePt(x1, t0, thick)
			b11 := bladePt(x1, t1, thick)
			b01 := bladePt(x0, t1, thick)
			ms.bodyPaint.addQuad(b10, b00, b01, b11, 0.8)

			// Top and bottom edge caps
			if vi == 0 {
				ms.bladeSteel.addQuad(b00, b10, f10, f00, 1.0)
			}
			if vi == vSteps-1 {
				ms.bodyPaint.addQuad(f01, f11, b11, b01, 1.0)
			}
			// Left and right end cheek plates
			if xi == 0 {
				ms.bladeSteel.addQuad(b00, f00, f01, b01, 1.0)
			}
			if xi == len(xs)-2 {
				ms.bladeSteel.addQuad(f10, b10, b11, f11, 1.0)
			}
		}
	}

	// Rear structural box reinforcement ribs on the back of the blade.
	for _, rx := range []float64{-centerW * 0.42, 0, centerW * 0.42} {
		pBot := bladePt(rx, 0.12, thick+0.06)
		pTop := bladePt(rx, 0.88, thick+0.06)
		ms.bodyPaint.addBeam(pBot, pTop, 0.14, 0.18, mbldzVec3{0, 0, -1})
	}
	// Horizontal torsion box beam behind lower blade.
	ms.bodyPaint.addBeam(
		bladePt(-centerW*0.48, 0.25, thick+0.08),
		bladePt(centerW*0.48, 0.25, thick+0.08),
		0.18, 0.22, mbldzVec3{0, 1, 0},
	)

	// Style-specific blade attachments.
	switch cfg.Style {
	case mbldzStyleMining:
		// Top spill-guard grille above the U-blade.
		pTopL := bladePt(-centerW*0.48, 1.0, 0.04)
		pTopR := bladePt(centerW*0.48, 1.0, 0.04)
		guardTopL := mbldzAdd(pTopL, mbldzVec3{0, 0.32, -0.06})
		guardTopR := mbldzAdd(pTopR, mbldzVec3{0, 0.32, -0.06})
		ms.ropsFrame.addBeam(guardTopL, guardTopR, 0.07, 0.07, mbldzVec3{0, 1, 0})
		for i := 0; i < 9; i++ {
			f := float64(i) / 8.0
			p0 := mbldzAdd(mbldzScale(pTopL, 1-f), mbldzScale(pTopR, f))
			p1 := mbldzAdd(mbldzScale(guardTopL, 1-f), mbldzScale(guardTopR, f))
			ms.ropsFrame.addBeam(p0, p1, 0.045, 0.045, mbldzVec3{0, 0, 1})
		}

	case mbldzStyleForestry:
		// Serrated root-rake clearing tines protruding forward & downward along bottom of blade.
		tineCount := 9
		for i := 0; i < tineCount; i++ {
			tx := -bladeW*0.44 + bladeW*0.88*float64(i)/float64(tineCount-1)
			pRoot := bladePt(tx, 0.24, -0.04)
			pMid := mbldzAdd(bladePt(tx, 0.02, -0.24), mbldzVec3{0, 0.02, 0})
			pTip := mbldzAdd(pMid, mbldzVec3{0, -0.04, 0.26})
			ms.bladeSteel.addBeam(pRoot, pMid, 0.075, 0.14, mbldzVec3{0, 1, 0})
			ms.bladeSteel.addBeam(pMid, pTip, 0.060, 0.09, mbldzVec3{0, 1, 0})
		}
		// Reinforced upper forestry brush-catcher bar.
		ms.ropsFrame.addBeam(
			mbldzAdd(bladePt(-bladeW*0.46, 1.0, 0.02), mbldzVec3{0, 0.24, 0.08}),
			mbldzAdd(bladePt(bladeW*0.46, 1.0, 0.02), mbldzVec3{0, 0.24, 0.08}),
			0.09, 0.09, mbldzVec3{0, 1, 0},
		)

	case mbldzStyleArmored:
		// Heavy vertical combat breaching teeth & reinforced cheek armor.
		for i := 0; i < 5; i++ {
			tx := -centerW*0.42 + centerW*0.84*float64(i)/4.0
			p0 := bladePt(tx, 0.06, -0.02)
			p1 := bladePt(tx, 0.94, -0.02)
			ms.ropsFrame.addBeam(p0, p1, 0.08, 0.10, mbldzVec3{0, 0, 1})
		}
	}

	// Twin heavy push-arms connecting outer track frame trunnions to lower blade back.
	trunZ := zRear + (zFront-zRear)*0.40
	trunY := 0.58
	for _, side := range []float64{-1, 1} {
		pTrun := mbldzVec3{side * (trackCenterX + trackW*0.48), trunY, trunZ}
		pBladeBot := bladePt(side*(centerW*0.44), 0.16, thick+0.10)
		pBladeTop := bladePt(side*(centerW*0.40), 0.72, thick+0.10)

		// Main lower push-arm beam
		ms.trackMetal.addBeam(pTrun, pBladeBot, 0.20, 0.24, mbldzVec3{0, 1, 0})
		// Upper diagonal pitch/tilt strut
		pArmMid := mbldzAdd(mbldzScale(pTrun, 0.42), mbldzScale(pBladeBot, 0.58))
		ms.trackMetal.addBeam(pArmMid, pBladeTop, 0.11, 0.11, mbldzVec3{0, 1, 0})

		// Twin vertical hydraulic blade-lift cylinders mounted on nose trunnion yokes.
		yokeTop := mbldzVec3{side * (bodyW * 0.34), noseTopY + 0.16, zNose + 0.14}
		clevisBot := bladePt(side*(bodyW*0.34), 0.62, thick+0.04)

		// Trunnion yoke bracket on nose
		ms.bodyPaint.addBox(yokeTop[0], yokeTop[1]-0.08, zNose+0.02, 0.22, 0.24, 0.30)

		// Painted outer hydraulic cylinder barrel (upper 58%)
		pSplit := mbldzAdd(mbldzScale(yokeTop, 0.42), mbldzScale(clevisBot, 0.58))
		ms.bodyPaint.addCylinder(yokeTop, pSplit, 0.105, 0.105, 14, true, true)
		// Shiny chrome piston rod (lower 42% extending to blade clevis)
		ms.chrome.addCylinder(pSplit, clevisBot, 0.058, 0.058, 14, true, true)
	}
}

// -----------------------------------------------------------------------------
// Rear Attachment: Multi-Shank Ripper or Forestry Towing Winch
// -----------------------------------------------------------------------------

func mbldzBuildRearAttachment(ms *mbldzMatSet, cfg mbldzOptions, bodyW, zRear, yBelly float64) {
	switch cfg.Style {
	case mbldzStyleMining, mbldzStyleArmored:
		// Heavy rear hydraulic multi-shank rock ripper (3 shanks for mining, 2 for armored).
		// Controlled by -lift: higher -lift drops the ripper carriage lower toward the ground.
		drop := cfg.Lift * 0.46
		beamZ := zRear - 0.88
		beamY := yBelly + 0.86 - drop
		beamW := bodyW * 0.92

		// Rear mounting bracket bolted to chassis tail.
		ms.trackMetal.addBox(0, yBelly+0.68, zRear-0.14, bodyW*0.76, 0.72, 0.28)

		// Heavy ripper carriage box beam.
		ms.bodyPaint.addBox(0, beamY, beamZ, beamW, 0.32, 0.36)

		// Parallel linkage arms (upper & lower) from chassis bracket to carriage beam.
		for _, sx := range []float64{-1, 1} {
			lx := sx * (bodyW * 0.32)
			ms.trackMetal.addBeam(
				mbldzVec3{lx, yBelly + 0.46, zRear - 0.20},
				mbldzVec3{lx, beamY - 0.06, beamZ + 0.10},
				0.12, 0.14, mbldzVec3{0, 1, 0},
			)
			ms.trackMetal.addBeam(
				mbldzVec3{lx, yBelly + 0.88, zRear - 0.20},
				mbldzVec3{lx, beamY + 0.10, beamZ + 0.10},
				0.10, 0.12, mbldzVec3{0, 1, 0},
			)

			// Twin rear hydraulic lift cylinders (painted barrel + chrome rod).
			cylTop := mbldzVec3{lx, yBelly + 1.18, zRear - 0.22}
			cylBot := mbldzVec3{lx, beamY + 0.14, beamZ - 0.02}
			cylMid := mbldzAdd(mbldzScale(cylTop, 0.45), mbldzScale(cylBot, 0.55))
			ms.bodyPaint.addCylinder(cylTop, cylMid, 0.085, 0.085, 12, true, true)
			ms.chrome.addCylinder(cylMid, cylBot, 0.048, 0.048, 12, true, true)
		}

		// Curved forged steel ripper shanks + hardened tips.
		var shankXs []float64
		if cfg.Style == mbldzStyleMining {
			shankXs = []float64{-beamW * 0.38, 0, beamW * 0.38}
		} else {
			shankXs = []float64{-beamW * 0.32, beamW * 0.32}
		}
		for _, sx := range shankXs {
			pTop := mbldzVec3{sx, beamY + 0.26, beamZ - 0.04}
			pKnee := mbldzVec3{sx, beamY - 0.34, beamZ - 0.14}
			tipY := math.Max(0.05, beamY-0.78)
			pTip := mbldzVec3{sx, tipY, beamZ + 0.12}

			// Shank pocket collar on beam
			ms.trackMetal.addBox(sx, beamY, beamZ-0.04, 0.18, 0.40, 0.24)
			// Upper vertical shank
			ms.trackMetal.addBeam(pTop, pKnee, 0.10, 0.20, mbldzVec3{0, 0, -1})
			// Curved lower tooth shank
			ms.bladeSteel.addBeam(pKnee, pTip, 0.09, 0.16, mbldzVec3{0, 0, -1})
		}

	case mbldzStyleForestry:
		// Heavy-duty rear forestry logging towing winch.
		winchZ := zRear - 0.48
		winchY := yBelly + 0.76
		winchW := bodyW * 0.78
		ms.bodyPaint.addBox(0, winchY, winchZ, winchW, 0.78, 0.74)

		// Cable drum housing & horizontal steel wire-rope spool.
		ms.trackMetal.addCylinder(
			mbldzVec3{-winchW * 0.36, winchY + 0.06, winchZ - 0.14},
			mbldzVec3{winchW * 0.36, winchY + 0.06, winchZ - 0.14},
			0.26, 0.26, 16, true, true,
		)
		// Fairlead guide rollers at rear mouth (2 vertical, 2 horizontal).
		fairZ := winchZ - 0.42
		for _, sx := range []float64{-1, 1} {
			ms.chrome.addCylinder(
				mbldzVec3{sx * 0.26, winchY - 0.16, fairZ},
				mbldzVec3{sx * 0.26, winchY + 0.28, fairZ},
				0.045, 0.045, 10, true, true,
			)
		}
		for _, sy := range []float64{-0.18, 0.26} {
			ms.chrome.addCylinder(
				mbldzVec3{-0.26, winchY + sy, fairZ},
				mbldzVec3{0.26, winchY + sy, fairZ},
				0.045, 0.045, 10, true, true,
			)
		}
		// Rear tow shackle / drawbar hook.
		ms.trackMetal.addBox(0, winchY-0.36, fairZ-0.08, 0.24, 0.12, 0.28)
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly, Scaling, Grounding, Tangents & GLB Export
// -----------------------------------------------------------------------------

func mbldzBuildStyle(cfg mbldzOptions, rng *mbldzRNG) []mbldzMatSpec {
	ms := mbldzNewMatSet(cfg)

	var trackCenterX, trackW, bodyW, zRear, zFront, zNose, yBelly float64
	highDrive := true

	switch cfg.Style {
	case mbldzStyleMining:
		// Massive D10/D11 class high-drive mining crawler bulldozer
		trackCenterX = 1.24
		trackW = 0.78
		bodyW = 1.62
		zRear = -2.25
		zFront = 2.05
		zNose = 2.25
		yBelly = 0.56
		highDrive = true
	case mbldzStyleForestry:
		// Agile land-clearing forestry dozer with long oval tracks
		trackCenterX = 1.08
		trackW = 0.66
		bodyW = 1.44
		zRear = -2.05
		zFront = 1.85
		zNose = 2.02
		yBelly = 0.52
		highDrive = false
	case mbldzStyleArmored:
		// Military combat engineering high-drive armored bulldozer
		trackCenterX = 1.18
		trackW = 0.74
		bodyW = 1.56
		zRear = -2.15
		zFront = 1.98
		zNose = 2.18
		yBelly = 0.55
		highDrive = true
	}

	mbldzBuildTrackUndercarriage(ms, cfg, rng, trackCenterX, trackW, zRear, zFront, highDrive)
	hoodTopY, noseTopY := mbldzBuildChassisAndHood(ms, cfg, rng, bodyW, zRear, zNose, yBelly)
	mbldzBuildCabAndROPS(ms, cfg, bodyW, zRear, zNose, hoodTopY-0.18, noseTopY)
	mbldzBuildDozerBlade(ms, cfg, trackCenterX, trackW, bodyW, zRear, zFront, zNose, noseTopY)
	mbldzBuildRearAttachment(ms, cfg, bodyW, zRear, yBelly)

	return ms.specs
}

func mbldzComputeBounds(specs []mbldzMatSpec) scenecore4.Box {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	found := false
	for _, sp := range specs {
		for _, p := range sp.mesh.pos {
			found = true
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
	if !found {
		return scenecore4.Box{}
	}
	return scenecore4.Box{
		Min: [3]float64{minX, minY, minZ},
		Max: [3]float64{maxX, maxY, maxZ},
	}
}

func mbldzTransformAndGround(specs []mbldzMatSpec, cfg mbldzOptions) scenecore4.Box {
	raw := mbldzComputeBounds(specs)
	rawW := raw.Max[0] - raw.Min[0]
	rawH := raw.Max[1] - raw.Min[1]
	rawD := raw.Max[2] - raw.Min[2]
	if rawW < mbldzEps || rawH < mbldzEps || rawD < mbldzEps {
		return raw
	}

	sx, sy, sz := 1.0, 1.0, 1.0
	if cfg.Width > 0 {
		sx = cfg.Width / rawW
	}
	if cfg.Height > 0 {
		sy = cfg.Height / rawH
	}
	if cfg.Depth > 0 {
		sz = cfg.Depth / rawD
	}

	cx := (raw.Min[0] + raw.Max[0]) * 0.5
	cz := (raw.Min[2] + raw.Max[2]) * 0.5
	minY := raw.Min[1]

	// Inverse-transpose scale for normals: (1/sx, 1/sy, 1/sz).
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, sp := range specs {
		for i := range sp.mesh.pos {
			p := sp.mesh.pos[i]
			sp.mesh.pos[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := sp.mesh.nrm[i]
			sp.mesh.nrm[i] = mbldzNorm3(float64(n.X)*invX, float64(n.Y)*invY, float64(n.Z)*invZ)
		}
	}
	return mbldzComputeBounds(specs)
}

func mbldzComputeTangents(mesh *render3d.Mesh) {
	if n := len(mesh.Positions); n > 0 && len(mesh.Normals) == n && len(mesh.UVs) == n && scenemesh.MikkTSpaceTangents(mesh) == nil {
		return
	}
	nVerts := len(mesh.Positions)
	if nVerts == 0 || len(mesh.Normals) != nVerts || len(mesh.UVs) != nVerts {
		return
	}
	tan1 := make([]mbldzVec3, nVerts)
	tan2 := make([]mbldzVec3, nVerts)

	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		i0, i1, i2 := mesh.Indices[i], mesh.Indices[i+1], mesh.Indices[i+2]
		p0, p1, p2 := mesh.Positions[i0], mesh.Positions[i1], mesh.Positions[i2]
		u0, u1, u2 := mesh.UVs[i0], mesh.UVs[i1], mesh.UVs[i2]

		x1 := float64(p1.X - p0.X)
		y1 := float64(p1.Y - p0.Y)
		z1 := float64(p1.Z - p0.Z)
		x2 := float64(p2.X - p0.X)
		y2 := float64(p2.Y - p0.Y)
		z2 := float64(p2.Z - p0.Z)

		s1 := float64(u1.X - u0.X)
		t1 := float64(u1.Y - u0.Y)
		s2 := float64(u2.X - u0.X)
		t2 := float64(u2.Y - u0.Y)

		denom := s1*t2 - s2*t1
		if math.Abs(denom) < mbldzEps {
			continue
		}
		r := 1.0 / denom
		sdir := mbldzVec3{(t2*x1 - t1*x2) * r, (t2*y1 - t1*y2) * r, (t2*z1 - t1*z2) * r}
		tdir := mbldzVec3{(s1*x2 - s2*x1) * r, (s1*y2 - s2*y1) * r, (s1*z2 - s2*z1) * r}

		for _, idx := range [3]uint32{i0, i1, i2} {
			tan1[idx] = mbldzAdd(tan1[idx], sdir)
			tan2[idx] = mbldzAdd(tan2[idx], tdir)
		}
	}

	tangents := make([]math3d.Vec4, nVerts)
	for i := 0; i < nVerts; i++ {
		n := mbldzVec3{float64(mesh.Normals[i].X), float64(mesh.Normals[i].Y), float64(mesh.Normals[i].Z)}
		t := tan1[i]
		dot := n[0]*t[0] + n[1]*t[1] + n[2]*t[2]
		tx, ty, tz := t[0]-n[0]*dot, t[1]-n[1]*dot, t[2]-n[2]*dot
		l := math.Sqrt(tx*tx + ty*ty + tz*tz)
		if l < mbldzEps {
			ref := mbldzVec3{1, 0, 0}
			if math.Abs(n[0]) > 0.9 {
				ref = mbldzVec3{0, 0, 1}
			}
			ortho := mbldzUnit(mbldzCross(n, ref))
			tangents[i] = math3d.Vec4{X: float32(ortho[0]), Y: float32(ortho[1]), Z: float32(ortho[2]), W: 1}
			continue
		}
		tx, ty, tz = tx/l, ty/l, tz/l
		c := mbldzCross(n, mbldzVec3{tx, ty, tz})
		w := float32(1.0)
		if c[0]*tan2[i][0]+c[1]*tan2[i][1]+c[2]*tan2[i][2] < 0 {
			w = -1.0
		}
		tangents[i] = math3d.Vec4{X: float32(tx), Y: float32(ty), Z: float32(tz), W: w}
	}
	mesh.Tangents = tangents
}

func mbldzBuildScene(opts mbldzOptions) (*scenemodel.Built, mbldzReport, error) {
	cfg, err := mbldzNormalizeOptions(opts)
	if err != nil {
		return nil, mbldzReport{}, err
	}
	rng := mbldzNewRNG(cfg.Seed)
	specs := mbldzBuildStyle(cfg, rng)
	bounds := mbldzTransformAndGround(specs, cfg)

	var (
		parts       []scenemodel.Part
		usedMats    []string
		matNames    = make(map[uint32]string)
		totalVerts  int
		totalTris   int
		nextID      uint32
		hasUVs      = true
		hasTangents = true
	)

	for _, sp := range specs {
		if len(sp.mesh.pos) == 0 || len(sp.mesh.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sp.mesh.pos,
			Normals:   sp.mesh.nrm,
			UVs:       sp.mesh.uv,
			Indices:   authorwinding.FaceOutward(sp.mesh.pos, sp.mesh.nrm, sp.mesh.idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		mbldzComputeTangents(&mesh)
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}

		mat := scenemodel.Material{
			Name:      sp.name,
			BaseColor: sp.color,
			Metallic:  sp.metallic,
			Roughness: sp.roughness,
			Clearcoat: sp.clearcoat,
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

	nodeName := "mesh_bulldozertrack_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mbldzReport{}, err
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

	rep := mbldzReport{
		Style:       cfg.Style,
		Width:       bounds.Max[0] - bounds.Min[0],
		Depth:       bounds.Max[2] - bounds.Min[2],
		Height:      bounds.Max[1] - bounds.Min[1],
		Lift:        cfg.Lift,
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

func mbldzWriteGLB(outPath string, opts mbldzOptions) (mbldzReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return mbldzReport{}, fmt.Errorf("gen mesh bulldozer: output path is empty")
	}
	built, rep, err := mbldzBuildScene(opts)
	if err != nil {
		return mbldzReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbldzReport{}, fmt.Errorf("gen mesh bulldozer: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbldzReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mbldzReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}
