package meshi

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshiceboxCommand = &clikit.Command{
	Name:    "meshicebox",
	Summary: "Generate procedural vintage icebox cabinet, general-store dairy cooler, and roadside ice merchandiser GLBs",
	Define:  mibxDefine,
}

const (
	mibxDefaultStyle = "antique"
	mibxDefaultOpen  = 0.0
	mibxDefaultSeed  = int64(1)
	mibxMinDim       = 0.25
	mibxMaxDim       = 10.0
	mibxCylSegs      = 14
)

type mibxOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Seed   int64
}

type mibxReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mibxResult struct {
	clikit.Result
	mibxReport
}

func mibxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mibxDefaultStyle, "icebox `style`: antique, store, or merchandiser")
	fs.Float64Var(&width, "width", 0, "cabinet width in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "cabinet depth in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "cabinet height in `metres` (0 uses style default)")
	fs.Float64Var(&open, "open", mibxDefaultOpen, "door or lid opening `fraction` in [0, 1]")
	fs.Int64Var(&seed, "seed", mibxDefaultSeed, "deterministic PRNG `seed` for interior and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh icebox takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh icebox needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mibxValidStyle(style) {
			return clikit.Usagef("-style must be antique, store, or merchandiser, got %q", style)
		}

		if err := mibxValidateDim("-width", width); err != nil {
			return err
		}
		if err := mibxValidateDim("-depth", depth); err != nil {
			return err
		}
		if err := mibxValidateDim("-height", height); err != nil {
			return err
		}
		if !mibxIsFinite(open) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", open)
		}

		opts := mibxOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Seed:   seed,
		}

		rep, err := mibxWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mibxResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshicebox"},
			mibxReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, open=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mibxValidStyle(style string) bool {
	switch style {
	case "antique", "store", "merchandiser":
		return true
	default:
		return false
	}
}

func mibxIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mibxValidateDim(flagName string, v float64) error {
	if !mibxIsFinite(v) || v < 0 {
		return clikit.Usagef("%s must be finite and >= 0, got %v", flagName, v)
	}
	if v > 0 && (v < mibxMinDim || v > mibxMaxDim) {
		return clikit.Usagef("%s must be 0 or in [%v, %v], got %v", flagName, mibxMinDim, mibxMaxDim, v)
	}
	return nil
}

func mibxResolveDims(opts mibxOptions) (w, d, h float64) {
	switch opts.Style {
	case "store":
		w, d, h = 1.48, 0.68, 1.88
	case "merchandiser":
		w, d, h = 1.36, 0.78, 1.04
	default: // antique
		w, d, h = 0.78, 0.52, 1.24
	}
	if opts.Width > 0 {
		w = opts.Width
	}
	if opts.Depth > 0 {
		d = opts.Depth
	}
	if opts.Height > 0 {
		h = opts.Height
	}
	return w, d, h
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mibxRNG struct {
	state uint64
}

func mibxNewRNG(seed int64) *mibxRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mibxRNG{state: s}
}

func (r *mibxRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mibxRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mibxRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material Palette & Mesh Builder
// -----------------------------------------------------------------------------

type mibxMatSpec struct {
	name        string
	color       [4]float32
	roughness   float32
	metallic    float32
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type mibxMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mibxParts struct {
	oak        *mibxMesh
	oakTrim    *mibxMesh
	brass      *mibxMesh
	zinc       *mibxMesh
	ice        *mibxMesh
	glass      *mibxMesh
	steelWhite *mibxMesh
	steelBlue  *mibxMesh
	darkIron   *mibxMesh
	cream      *mibxMesh
}

func mibxNewParts() *mibxParts {
	return &mibxParts{
		oak:        &mibxMesh{},
		oakTrim:    &mibxMesh{},
		brass:      &mibxMesh{},
		zinc:       &mibxMesh{},
		ice:        &mibxMesh{},
		glass:      &mibxMesh{},
		steelWhite: &mibxMesh{},
		steelBlue:  &mibxMesh{},
		darkIron:   &mibxMesh{},
		cream:      &mibxMesh{},
	}
}

// mibxHingeTransform rotates points around a pivot along either X or Y axis.
type mibxHingeTransform struct {
	active bool
	pivot  [3]float64
	axis   byte // 'x' or 'y'
	cosA   float64
	sinA   float64
}

func mibxIdentityTransform() mibxHingeTransform {
	return mibxHingeTransform{}
}

func mibxRotateY(px, py, pz, angle float64) mibxHingeTransform {
	if math.Abs(angle) < 1e-9 {
		return mibxHingeTransform{}
	}
	return mibxHingeTransform{
		active: true,
		pivot:  [3]float64{px, py, pz},
		axis:   'y',
		cosA:   math.Cos(angle),
		sinA:   math.Sin(angle),
	}
}

func mibxRotateX(px, py, pz, angle float64) mibxHingeTransform {
	if math.Abs(angle) < 1e-9 {
		return mibxHingeTransform{}
	}
	return mibxHingeTransform{
		active: true,
		pivot:  [3]float64{px, py, pz},
		axis:   'x',
		cosA:   math.Cos(angle),
		sinA:   math.Sin(angle),
	}
}

func (t mibxHingeTransform) apply(p [3]float64) [3]float64 {
	if !t.active {
		return p
	}
	dx := p[0] - t.pivot[0]
	dy := p[1] - t.pivot[1]
	dz := p[2] - t.pivot[2]
	switch t.axis {
	case 'y':
		rx := dx*t.cosA + dz*t.sinA
		rz := -dx*t.sinA + dz*t.cosA
		return [3]float64{t.pivot[0] + rx, t.pivot[1] + dy, t.pivot[2] + rz}
	case 'x':
		ry := dy*t.cosA - dz*t.sinA
		rz := dy*t.sinA + dz*t.cosA
		return [3]float64{t.pivot[0] + dx, t.pivot[1] + ry, t.pivot[2] + rz}
	default:
		return p
	}
}

func (m *mibxMesh) addQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx := e1[1]*e2[2] - e1[2]*e2[1]
	ny := e1[2]*e2[0] - e1[0]*e2[2]
	nz := e1[0]*e2[1] - e1[1]*e2[0]
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-12 {
		return
	}
	n := math3d.Vec3{X: float32(nx / nLen), Y: float32(ny / nLen), Z: float32(nz / nLen)}
	base := uint32(len(m.positions))
	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4][2]float64{uv0, uv1, uv2, uv3}
	for i := 0; i < 4; i++ {
		m.positions = append(m.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mibxMesh) addQuadT(xf mibxHingeTransform, p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	m.addQuad(xf.apply(p0), xf.apply(p1), xf.apply(p2), xf.apply(p3), uv0, uv1, uv2, uv3)
}

func (m *mibxMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addBoxT(mibxIdentityTransform(), cx, cy, cz, sx, sy, sz)
}

func (m *mibxMesh) addBoxT(xf mibxHingeTransform, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuadT(xf, [3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z back
	m.addQuadT(xf, [3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X right
	m.addQuadT(xf, [3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X left
	m.addQuadT(xf, [3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// +Y top
	m.addQuadT(xf, [3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y bottom
	m.addQuadT(xf, [3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

// addSlantedPrism builds an axis-aligned X prism whose top face slopes from yBack at z0 to yFront at z1.
func (m *mibxMesh) addSlantedPrismT(xf mibxHingeTransform, x0, x1, z0, z1, yBotBack, yBotFront, yTopBack, yTopFront float64) {
	if x1 <= x0+1e-6 || z1 <= z0+1e-6 {
		return
	}
	sx := x1 - x0
	sz := z1 - z0
	syF := math.Abs(yTopFront - yBotFront)
	syB := math.Abs(yTopBack - yBotBack)

	b00 := [3]float64{x0, yBotBack, z0}
	b10 := [3]float64{x1, yBotBack, z0}
	b11 := [3]float64{x1, yBotFront, z1}
	b01 := [3]float64{x0, yBotFront, z1}

	t00 := [3]float64{x0, yTopBack, z0}
	t10 := [3]float64{x1, yTopBack, z0}
	t11 := [3]float64{x1, yTopFront, z1}
	t01 := [3]float64{x0, yTopFront, z1}

	// +Z front
	m.addQuadT(xf, b01, b11, t11, t01, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, syF}, [2]float64{0, syF})
	// -Z back
	m.addQuadT(xf, b10, b00, t00, t10, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, syB}, [2]float64{0, syB})
	// +X right
	m.addQuadT(xf, b11, b10, t10, t11, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, syB}, [2]float64{0, syF})
	// -X left
	m.addQuadT(xf, b00, b01, t01, t00, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, syF}, [2]float64{0, syB})
	// +Y top
	m.addQuadT(xf, t01, t11, t10, t00, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y bottom
	m.addQuadT(xf, b00, b10, b11, b01, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

func (m *mibxMesh) addBoxRot(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	crx, srx := math.Cos(rx), math.Sin(rx)
	cry, sry := math.Cos(ry), math.Sin(ry)
	crz, srz := math.Cos(rz), math.Sin(rz)

	xform := func(lx, ly, lz float64) [3]float64 {
		x1 := lx*crz - ly*srz
		y1 := lx*srz + ly*crz
		z1 := lz

		y2 := y1*crx - z1*srx
		z2 := y1*srx + z1*crx
		x2 := x1

		x3 := x2*cry + z2*sry
		z3 := -x2*sry + z2*cry
		y3 := y2
		return [3]float64{cx + x3, cy + y3, cz + z3}
	}

	c000 := xform(-hx, -hy, -hz)
	c100 := xform(hx, -hy, -hz)
	c110 := xform(hx, hy, -hz)
	c010 := xform(-hx, hy, -hz)
	c001 := xform(-hx, -hy, hz)
	c101 := xform(hx, -hy, hz)
	c111 := xform(hx, hy, hz)
	c011 := xform(-hx, hy, hz)

	m.addQuad(c001, c101, c111, c011, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	m.addQuad(c100, c000, c010, c110, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	m.addQuad(c101, c100, c110, c111, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	m.addQuad(c000, c001, c011, c010, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	m.addQuad(c011, c111, c110, c010, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	m.addQuad(c000, c100, c101, c001, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

func (m *mibxMesh) addCylY(cx, y0, y1, cz, rBot, rTop float64, segs int) {
	m.addCylYT(mibxIdentityTransform(), cx, y0, y1, cz, rBot, rTop, segs)
}

func (m *mibxMesh) addCylYT(xf mibxHingeTransform, cx, y0, y1, cz, rBot, rTop float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	if y1 < y0 {
		y0, y1 = y1, y0
		rBot, rTop = rTop, rBot
	}
	h := y1 - y0
	if h <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	ringBot := make([][3]float64, segs)
	ringTop := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ringBot[i] = xf.apply([3]float64{cx + rBot*ca, y0, cz + rBot*sa})
		ringTop[i] = xf.apply([3]float64{cx + rTop*ca, y1, cz + rTop*sa})
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(ringBot[ni], ringBot[i], ringTop[i], ringTop[ni],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, h}, [2]float64{u0, h})
	}
	if rTop > 1e-6 {
		m.addCapFanAuto(xf.apply([3]float64{cx, y1, cz}), ringTop, true)
	}
	if rBot > 1e-6 {
		m.addCapFanAuto(xf.apply([3]float64{cx, y0, cz}), ringBot, false)
	}
}

func (m *mibxMesh) addCylX(x0, x1, cy, cz, r0, r1 float64, segs int) {
	m.addCylXT(mibxIdentityTransform(), x0, x1, cy, cz, r0, r1, segs)
}

func (m *mibxMesh) addCylXT(xf mibxHingeTransform, x0, x1, cy, cz, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	if x1 < x0 {
		x0, x1 = x1, x0
		r0, r1 = r1, r0
	}
	l := x1 - x0
	if l <= 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = xf.apply([3]float64{x0, cy + r0*ca, cz + r0*sa})
		ring1[i] = xf.apply([3]float64{x1, cy + r1*ca, cz + r1*sa})
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(ring0[i], ring0[ni], ring1[ni], ring1[i],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, l}, [2]float64{u0, l})
	}
	if r1 > 1e-6 {
		m.addCapFanAuto(xf.apply([3]float64{x1, cy, cz}), ring1, false)
	}
	if r0 > 1e-6 {
		m.addCapFanAuto(xf.apply([3]float64{x0, cy, cz}), ring0, true)
	}
}

func (m *mibxMesh) addCylZT(xf mibxHingeTransform, cx, cy, z0, z1, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	if z1 < z0 {
		z0, z1 = z1, z0
		r0, r1 = r1, r0
	}
	l := z1 - z0
	if l <= 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = xf.apply([3]float64{cx + r0*ca, cy + r0*sa, z0})
		ring1[i] = xf.apply([3]float64{cx + r1*ca, cy + r1*sa, z1})
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(ring0[ni], ring0[i], ring1[i], ring1[ni],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, l}, [2]float64{u0, l})
	}
	if r1 > 1e-6 {
		m.addCapFanAuto(xf.apply([3]float64{cx, cy, z1}), ring1, true)
	}
	if r0 > 1e-6 {
		m.addCapFanAuto(xf.apply([3]float64{cx, cy, z0}), ring0, false)
	}
}

func (m *mibxMesh) addCapFanAuto(center [3]float64, ring [][3]float64, reverse bool) {
	segs := len(ring)
	if segs < 3 {
		return
	}
	a, b := ring[0], ring[1]
	if reverse {
		a, b = ring[1], ring[0]
	}
	e1 := [3]float64{a[0] - center[0], a[1] - center[1], a[2] - center[2]}
	e2 := [3]float64{b[0] - center[0], b[1] - center[1], b[2] - center[2]}
	nx := e1[1]*e2[2] - e1[2]*e2[1]
	ny := e1[2]*e2[0] - e1[0]*e2[2]
	nz := e1[0]*e2[1] - e1[1]*e2[0]
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-12 {
		return
	}
	n := math3d.Vec3{X: float32(nx / nLen), Y: float32(ny / nLen), Z: float32(nz / nLen)}

	centerIdx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(center[0]), Y: float32(center[1]), Z: float32(center[2])})
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})

	ringStart := uint32(len(m.positions))
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		m.positions = append(m.positions, math3d.Vec3{
			X: float32(ring[i][0]),
			Y: float32(ring[i][1]),
			Z: float32(ring[i][2]),
		})
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{
			X: float32(0.5 + 0.5*math.Cos(ang)),
			Y: float32(0.5 + 0.5*math.Sin(ang)),
		})
	}
	for i := 0; i < segs; i++ {
		ia := ringStart + uint32(i)
		ib := ringStart + uint32((i+1)%segs)
		if reverse {
			m.indices = append(m.indices, centerIdx, ib, ia)
		} else {
			m.indices = append(m.indices, centerIdx, ia, ib)
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Prop & Hardware Helpers
// -----------------------------------------------------------------------------

// mibxAddIceBlock creates a slightly chamfered translucent ice block resting at y0.
func mibxAddIceBlock(p *mibxParts, cx, y0, cz, sx, sy, sz float64, rng *mibxRNG) {
	if sx <= 0.02 || sy <= 0.02 || sz <= 0.02 {
		return
	}
	// Core ice block plus slightly inset top/side crystal bevel layers for wet-ice specular facets.
	jitter := rng.rangeF(-0.004, 0.004)
	coreH := sy * 0.86
	p.ice.addBox(cx+jitter, y0+coreH*0.5, cz-jitter*0.5, sx, coreH, sz)
	p.ice.addBox(cx+jitter, y0+coreH+(sy-coreH)*0.5, cz-jitter*0.5, sx*0.90, sy-coreH, sz*0.90)
	// Subtle melted shoulder facet on front corner.
	p.ice.addBox(cx+jitter+sx*0.24, y0+coreH*0.96, cz+sz*0.18, sx*0.36, sy*0.10, sz*0.34)
}

// mibxAddMilkBottle adds a vintage glass dairy bottle with cream milk fill and foil cap.
func mibxAddMilkBottle(p *mibxParts, cx, y0, cz, h, r float64) {
	bodyH := h * 0.56
	shoulderH := h * 0.22
	neckH := h * 0.16
	capH := h * 0.06
	neckR := r * 0.44

	// Inner milk column.
	p.cream.addCylY(cx, y0+0.004, y0+bodyH+shoulderH*0.55, cz, r*0.84, r*0.76, 12)
	// Outer clear glass shell.
	p.glass.addCylY(cx, y0, y0+bodyH, cz, r, r, 12)
	p.glass.addCylY(cx, y0+bodyH, y0+bodyH+shoulderH, cz, r, neckR, 12)
	p.glass.addCylY(cx, y0+bodyH+shoulderH, y0+bodyH+shoulderH+neckH, cz, neckR, neckR*1.08, 12)
	// Foil/wax cap.
	p.brass.addCylY(cx, y0+bodyH+shoulderH+neckH, y0+bodyH+shoulderH+neckH+capH, cz, neckR*1.12, neckR*1.04, 10)
}

// mibxAddBrassStrapHinge builds an ornate cast-brass icebox strap hinge at a door edge.
// sideSign = -1 for left-hinged door (leaf extends +X), +1 for right-hinged door (leaf extends -X).
func mibxAddBrassStrapHinge(p *mibxParts, xf mibxHingeTransform, hingeX, hy, frontZ, leafLen, sideSign float64) {
	barrelR := 0.0085
	// Fixed cabinet jamb leaf + barrel knuckle (in world frame, stays on cabinet).
	jambX := hingeX + sideSign*0.018
	p.brass.addBox(jambX, hy, frontZ+0.004, 0.032, 0.032, 0.007)
	p.brass.addCylY(hingeX, hy-0.022, hy+0.022, frontZ+0.008, barrelR, barrelR, 10)
	// Decorative acorn finials on hinge pin.
	p.brass.addCylY(hingeX, hy+0.022, hy+0.030, frontZ+0.008, barrelR*0.85, 0.002, 8)
	p.brass.addCylY(hingeX, hy-0.030, hy-0.022, frontZ+0.008, 0.002, barrelR*0.85, 8)

	// Moving door strap leaf (transforms with door).
	dir := -sideSign // +1 if left-hinged, -1 if right-hinged
	strapCX := hingeX + dir*(leafLen*0.5+0.006)
	p.brass.addBoxT(xf, strapCX, hy, frontZ+0.005, leafLen, 0.024, 0.007)
	// Tapered decorative tip and raised rivet bosses.
	tipX := hingeX + dir*(leafLen+0.012)
	p.brass.addBoxT(xf, tipX, hy, frontZ+0.005, 0.016, 0.014, 0.007)
	for _, frac := range []float64{0.35, 0.72} {
		rx := hingeX + dir*(leafLen*frac+0.006)
		p.brass.addCylZT(xf, rx, hy, frontZ+0.008, frontZ+0.012, 0.0035, 0.0035, 8)
	}
}

// mibxAddBrassCamLatch builds a classic cast-brass icebox lever-cam latch.
// latchX is at the opening edge of the door; sideSign = +1 if on right edge of door, -1 if on left edge.
func mibxAddBrassCamLatch(p *mibxParts, xf mibxHingeTransform, latchX, ly, frontZ, sideSign float64) {
	// Stationary keeper catch on the cabinet stile.
	keeperX := latchX + sideSign*0.020
	p.brass.addBox(keeperX, ly, frontZ+0.006, 0.026, 0.056, 0.010)
	p.brass.addBox(keeperX-sideSign*0.006, ly, frontZ+0.016, 0.014, 0.026, 0.016)

	// Moving escutcheon plate & cam lever handle mounted on door edge.
	plateX := latchX - sideSign*0.022
	p.brass.addBoxT(xf, plateX, ly, frontZ+0.006, 0.034, 0.072, 0.008)
	// Pivot boss.
	p.brass.addCylZT(xf, plateX, ly+0.008, frontZ+0.009, frontZ+0.024, 0.009, 0.008, 10)
	// Cam nose engaging keeper.
	p.brass.addBoxT(xf, plateX+sideSign*0.016, ly+0.008, frontZ+0.018, 0.026, 0.014, 0.010)
	// Vertical contoured lever handle extending downward.
	p.brass.addBoxT(xf, plateX, ly-0.036, frontZ+0.024, 0.015, 0.088, 0.012)
	p.brass.addCylYT(xf, plateX, ly-0.082, ly-0.058, frontZ+0.026, 0.009, 0.007, 10)
}

// -----------------------------------------------------------------------------
// Style 1: Antique 1900s Golden-Oak Paneled Kitchen Icebox Cabinet
// -----------------------------------------------------------------------------

func mibxBuildAntique(w, d, h, open float64, rng *mibxRNG, p *mibxParts) {
	// Grounded on 4 short turned oak feet with brass caster forks & dark iron wheels.
	wheelR := 0.020
	casterH := wheelR*2 + 0.014 // 0.054m
	legH := math.Max(0.055, h*0.055)
	baseY := casterH + legH
	crownH := math.Max(0.045, h*0.045)
	bodyH := h - baseY - crownH
	bodyTop := baseY + bodyH

	wallT := math.Min(0.042, math.Min(w, d)*0.075)
	linerT := 0.008
	frontZ := d * 0.5
	backZ := -d * 0.5

	// 4 caster wheels + brass yokes + turned oak feet.
	footInsetX := w*0.5 - 0.065
	footInsetZ := d*0.5 - 0.060
	for _, sx := range []float64{-footInsetX, footInsetX} {
		for _, sz := range []float64{-footInsetZ, footInsetZ} {
			// Iron caster wheel touching y = 0.
			p.darkIron.addCylX(sx-0.009, sx+0.009, wheelR, sz, wheelR, wheelR, 12)
			// Brass caster fork & stem.
			p.brass.addBox(sx, wheelR+0.012, sz, 0.024, 0.022, 0.016)
			p.brass.addCylY(sx, wheelR*2, casterH, sz, 0.009, 0.012, 10)
			// Turned oak foot block.
			p.oakTrim.addCylY(sx, casterH, casterH+legH*0.55, sz, 0.028, 0.022, 12)
			p.oakTrim.addBox(sx, casterH+legH*0.775, sz, 0.062, legH*0.45, 0.062)
		}
	}

	// Lower skirt rails around the drip-pan bay (open in front for drip-pan access).
	skirtY := baseY - legH*0.36
	skirtH := legH * 0.72
	p.oakTrim.addBox(0, skirtY, backZ+0.016, w-0.06, skirtH, 0.024)
	for _, sx := range []float64{-w*0.5 + 0.018, w*0.5 - 0.018} {
		p.oakTrim.addBox(sx, skirtY, 0, 0.024, skirtH, d-0.08)
	}
	// Recessed galvanized zinc drip pan resting on underside rails.
	panW := w * 0.56
	panD := d * 0.64
	panH := math.Min(0.036, legH*0.62)
	panY0 := casterH + 0.008
	p.zinc.addBox(0, panY0+0.004, 0.02, panW, 0.008, panD)
	p.zinc.addBox(0, panY0+panH*0.5, 0.02+panD*0.5-0.004, panW, panH, 0.008)
	p.zinc.addBox(0, panY0+panH*0.5, 0.02-panD*0.5+0.004, panW, panH, 0.008)
	p.zinc.addBox(-panW*0.5+0.004, panY0+panH*0.5, 0.02, 0.008, panH, panD)
	p.zinc.addBox(panW*0.5-0.004, panY0+panH*0.5, 0.02, 0.008, panH, panD)
	// Rolled front lip & brass pull tab on drip pan.
	p.zinc.addBox(0, panY0+panH, 0.02+panD*0.5+0.008, panW+0.014, 0.007, 0.016)
	p.brass.addBox(0, panY0+panH*0.55, 0.02+panD*0.5+0.012, 0.065, 0.012, 0.012)

	// Base molding plinth & floor slab.
	p.oakTrim.addBox(0, baseY+0.016, 0, w+0.024, 0.032, d+0.022)
	floorTop := baseY + 0.032 + wallT*0.6
	p.oak.addBox(0, baseY+0.032+wallT*0.3, 0, w, wallT*0.6, d)

	// Carcass back wall & side walls (hollow interior cavity for open doors).
	inW := w - wallT*2
	inD := d - wallT
	inH := bodyTop - floorTop - wallT*0.6
	ceilBot := floorTop + inH

	p.oak.addBox(0, floorTop+inH*0.5, backZ+wallT*0.5, w, inH, wallT)
	for _, side := range []float64{-1, 1} {
		sx := side * (w*0.5 - wallT*0.5)
		p.oak.addBox(sx, floorTop+inH*0.5, -0.002, wallT, inH, d-0.004)

		// Frame-and-panel oak side relief (top/mid/bottom rails + recessed panel molding).
		faceX := side * (w*0.5 + 0.006)
		p.oakTrim.addBox(faceX, bodyTop-0.045, 0, 0.012, 0.070, d-0.02)
		p.oakTrim.addBox(faceX, floorTop+0.035, 0, 0.012, 0.070, d-0.02)
		p.oakTrim.addBox(faceX, floorTop+inH*0.56, 0, 0.012, 0.055, d-0.08)
		p.oakTrim.addBox(faceX, floorTop+inH*0.5, frontZ-0.038, 0.012, inH, 0.056)
		p.oakTrim.addBox(faceX, floorTop+inH*0.5, backZ+0.038, 0.012, inH, 0.056)
	}
	// Top ceiling slab + stepped overhanging oak cornice crown.
	p.oak.addBox(0, ceilBot+wallT*0.3, 0, w, wallT*0.6, d)
	p.oakTrim.addBox(0, bodyTop+crownH*0.28, 0, w+0.034, crownH*0.52, d+0.030)
	p.oak.addBox(0, bodyTop+crownH*0.76, 0, w+0.060, crownH*0.48, d+0.054)

	// Front face frame stiles and divider cross-rails.
	stileW := math.Max(0.048, w*0.075)
	divY := floorTop + inH*0.56
	divH := 0.052
	topRailH := 0.048
	botRailH := 0.036
	for _, side := range []float64{-1, 1} {
		p.oakTrim.addBox(side*(w*0.5-stileW*0.5+0.001), floorTop+inH*0.5, frontZ-0.016, stileW, inH, 0.032)
	}
	p.oakTrim.addBox(0, ceilBot-topRailH*0.5, frontZ-0.016, w-stileW*2, topRailH, 0.032)
	p.oakTrim.addBox(0, divY, frontZ-0.016, w-stileW*2, divH, 0.032)
	p.oakTrim.addBox(0, floorTop+botRailH*0.5, frontZ-0.016, w-stileW*2, botRailH, 0.032)

	// Brass maker's medallion plaque centered on top cross-rail.
	p.brass.addBox(0, ceilBot-topRailH*0.5, frontZ+0.003, math.Min(0.14, w*0.22), 0.022, 0.005)

	// Galvanized zinc interior liner (back, left, right, floor, ceiling, and divider baffle).
	zBack := backZ + wallT + linerT*0.5
	zSpanD := inD - 0.034
	zMidZ := backZ + wallT + zSpanD*0.5
	p.zinc.addBox(0, floorTop+inH*0.5, zBack, inW, inH, linerT)
	p.zinc.addBox(-inW*0.5+linerT*0.5, floorTop+inH*0.5, zMidZ, linerT, inH, zSpanD)
	p.zinc.addBox(inW*0.5-linerT*0.5, floorTop+inH*0.5, zMidZ, linerT, inH, zSpanD)
	p.zinc.addBox(0, floorTop+linerT*0.5, zMidZ, inW, linerT, zSpanD)
	p.zinc.addBox(0, ceilBot-linerT*0.5, zMidZ, inW, linerT, zSpanD)

	// Insulated baffle deck separating upper ice chamber from lower food chamber.
	baffleTop := divY + divH*0.35
	p.zinc.addBox(0, divY, zMidZ, inW-linerT*2, 0.022, zSpanD-0.04)
	// Zinc meltwater drain pipe descending down the back wall into the drip pan.
	p.zinc.addCylY(0, panY0+panH*0.6, divY, zBack+0.018, 0.010, 0.010, 10)
	p.zinc.addCylY(0, divY-0.012, baffleTop+0.004, zBack+0.018, 0.012, 0.022, 10)

	// Slatted zinc ice rack & glistening translucent ice block in upper chamber.
	rackY := baffleTop + 0.018
	for i := 0; i < 5; i++ {
		rz := backZ + wallT + 0.045 + float64(i)*(zSpanD-0.09)/4.0
		p.zinc.addBox(0, rackY, rz, inW-0.04, 0.008, 0.016)
	}
	iceChamberH := (ceilBot - topRailH) - (rackY + 0.008)
	iceW := (inW - 0.08) * rng.rangeF(0.76, 0.86)
	iceD := (zSpanD - 0.08) * rng.rangeF(0.74, 0.84)
	iceH := iceChamberH * rng.rangeF(0.68, 0.80)
	mibxAddIceBlock(p, rng.rangeF(-0.015, 0.015), rackY+0.005, zMidZ-0.01, iceW, iceH, iceD, rng)

	// Lower food compartment: two galvanized slatted shelves + vintage dairy props.
	foodBot := floorTop + botRailH
	foodTop := divY - divH*0.5
	foodH := foodTop - foodBot
	shelf1Y := foodBot + foodH*0.38
	shelf2Y := foodBot + foodH*0.72
	for _, sy := range []float64{shelf1Y, shelf2Y} {
		for i := 0; i < 6; i++ {
			sz := backZ + wallT + 0.035 + float64(i)*(zSpanD-0.07)/5.0
			p.zinc.addBox(0, sy, sz, inW-0.024, 0.007, 0.014)
		}
	}
	// Vintage milk bottles & stoneware butter crock inside lower compartment.
	bottleH := math.Min(0.18, foodH*0.28)
	bottleR := math.Min(0.032, inW*0.055)
	mibxAddMilkBottle(p, -inW*0.24+rng.rangeF(-0.01, 0.01), shelf1Y+0.004, zMidZ+0.01, bottleH, bottleR)
	mibxAddMilkBottle(p, -inW*0.09+rng.rangeF(-0.01, 0.01), shelf1Y+0.004, zMidZ-0.02, bottleH*0.95, bottleR)
	// Ceramic butter crock on lower floor.
	crockR := math.Min(0.058, inW*0.10)
	crockH := math.Min(0.11, foodH*0.24)
	p.cream.addCylY(inW*0.18+rng.rangeF(-0.015, 0.015), floorTop+linerT, floorTop+linerT+crockH, zMidZ, crockR, crockR*0.94, 12)
	p.oakTrim.addCylY(inW*0.18, floorTop+linerT+crockH, floorTop+linerT+crockH+0.014, zMidZ, crockR*1.02, crockR*0.96, 12)

	// Upper & lower hinged oak doors (both hinged on left stile, swinging outward around Y).
	doorW := w - stileW*1.35
	doorThick := 0.034
	hingeX := -doorW * 0.5
	doorFrontZ := frontZ + doorThick*0.5

	buildOakDoor := func(y0, y1, openAngle float64) {
		dh := y1 - y0
		cy := (y0 + y1) * 0.5
		xf := mibxRotateY(hingeX, cy, frontZ+0.008, -openAngle)

		// Outer insulated oak door slab.
		p.oak.addBoxT(xf, 0, cy, doorFrontZ, doorW, dh, doorThick)
		// Perimeter frame stiles/rails creating a recessed raised-panel silhouette on front face.
		frameW := math.Min(0.058, doorW*0.14)
		p.oakTrim.addBoxT(xf, -doorW*0.5+frameW*0.5, cy, frontZ+doorThick+0.005, frameW, dh, 0.010)
		p.oakTrim.addBoxT(xf, doorW*0.5-frameW*0.5, cy, frontZ+doorThick+0.005, frameW, dh, 0.010)
		p.oakTrim.addBoxT(xf, 0, y1-frameW*0.5, frontZ+doorThick+0.005, doorW-frameW*2, frameW, 0.010)
		p.oakTrim.addBoxT(xf, 0, y0+frameW*0.5, frontZ+doorThick+0.005, doorW-frameW*2, frameW, 0.010)
		// Raised center panel bevel.
		p.oak.addBoxT(xf, 0, cy, frontZ+doorThick+0.004, doorW-frameW*2.5, dh-frameW*2.5, 0.008)
		// Inner galvanized zinc liner + dark rubber perimeter gasket.
		p.zinc.addBoxT(xf, 0, cy, frontZ+0.002, doorW-0.04, dh-0.04, 0.006)
		p.darkIron.addBoxT(xf, 0, y1-0.008, frontZ+0.001, doorW-0.012, 0.010, 0.006)
		p.darkIron.addBoxT(xf, 0, y0+0.008, frontZ+0.001, doorW-0.012, 0.010, 0.006)

		// Two ornate cast-brass strap hinges on left edge.
		leafLen := math.Min(0.11, doorW*0.20)
		mibxAddBrassStrapHinge(p, xf, hingeX, y0+dh*0.22, frontZ+doorThick, leafLen, -1)
		mibxAddBrassStrapHinge(p, xf, hingeX, y0+dh*0.78, frontZ+doorThick, leafLen, -1)

		// Ornate cast-brass lever-cam latch on right edge.
		mibxAddBrassCamLatch(p, xf, doorW*0.5, cy, frontZ+doorThick, 1)
	}

	upperAngle := open * (105.0 * math.Pi / 180.0)
	lowerAngle := open * (92.0 * math.Pi / 180.0)
	buildOakDoor(divY+divH*0.25, ceilBot-topRailH*0.25, upperAngle)
	buildOakDoor(floorTop+botRailH*0.25, divY-divH*0.25, lowerAngle)
}

// -----------------------------------------------------------------------------
// Style 2: Vintage 1920s General-Store Glass-Front Dairy/Butcher Ice Cooler
// -----------------------------------------------------------------------------

func mibxBuildStore(w, d, h, open float64, rng *mibxRNG, p *mibxParts) {
	// Grounded on heavy oak base plinth & low commercial leveling blocks at y = 0.
	footH := 0.026
	plinthH := math.Max(0.11, h*0.075)
	baseY := footH + plinthH
	crownH := math.Max(0.085, h*0.055)
	bodyTop := h - crownH

	wallT := math.Min(0.052, math.Min(w, d)*0.075)
	linerT := 0.008
	frontZ := d * 0.5
	backZ := -d * 0.5

	// Corner leveling feet touching y = 0.
	for _, sx := range []float64{-w*0.5 + 0.07, 0, w*0.5 - 0.07} {
		for _, sz := range []float64{-d*0.5 + 0.07, d*0.5 - 0.07} {
			p.darkIron.addBox(sx, footH*0.5, sz, 0.085, footH, 0.085)
		}
	}
	// Heavy base plinth with recessed drip-tray drawer.
	p.oakTrim.addBox(0, footH+plinthH*0.5, 0, w+0.02, plinthH, d+0.016)
	// Galvanized drip tray pull-out drawer front + brass handle in base apron.
	p.zinc.addBox(0, footH+plinthH*0.5, frontZ+0.011, w*0.42, plinthH*0.55, 0.010)
	p.brass.addBox(0, footH+plinthH*0.5, frontZ+0.022, 0.11, 0.016, 0.016)

	// Main carcass shell (back, left, right, floor, ceiling).
	floorTop := baseY + wallT*0.7
	inW := w - wallT*2
	inD := d - wallT
	inH := bodyTop - floorTop - wallT*0.7
	ceilBot := floorTop + inH

	p.oak.addBox(0, baseY+wallT*0.35, 0, w, wallT*0.7, d)
	p.oak.addBox(0, ceilBot+wallT*0.35, 0, w, wallT*0.7, d)
	p.oak.addBox(0, floorTop+inH*0.5, backZ+wallT*0.5, w, inH, wallT)
	for _, side := range []float64{-1, 1} {
		p.oak.addBox(side*(w*0.5-wallT*0.5), floorTop+inH*0.5, 0, wallT, inH, d)
		// Twin vertical raised-panel frames on outer sides.
		fx := side * (w*0.5 + 0.007)
		p.oakTrim.addBox(fx, bodyTop-0.06, 0, 0.014, 0.09, d-0.02)
		p.oakTrim.addBox(fx, floorTop+0.04, 0, 0.014, 0.09, d-0.02)
		p.oakTrim.addBox(fx, floorTop+inH*0.52, 0, 0.014, 0.07, d-0.06)
		p.oakTrim.addBox(fx, floorTop+inH*0.5, frontZ-0.045, 0.014, inH, 0.07)
		p.oakTrim.addBox(fx, floorTop+inH*0.5, backZ+0.045, 0.014, inH, 0.07)
	}

	// Stepped commercial crown cornice & carved crest header with brass store sign bar.
	p.oakTrim.addBox(0, bodyTop+crownH*0.25, 0, w+0.048, crownH*0.48, d+0.036)
	p.oak.addBox(0, bodyTop+crownH*0.74, 0, w+0.080, crownH*0.52, d+0.062)
	// Brass dairy nameplate on front fascia.
	p.brass.addBox(0, bodyTop+crownH*0.32, frontZ+0.022, math.Min(0.46, w*0.38), crownH*0.34, 0.008)

	// Front pilasters (left, center mullion, right) and upper bunker fascia.
	stileW := math.Max(0.064, w*0.055)
	bunkerY := floorTop + inH*0.78
	for _, sx := range []float64{-w*0.5 + stileW*0.5, 0, w*0.5 - stileW*0.5} {
		p.oakTrim.addBox(sx, floorTop+inH*0.5, frontZ-0.020, stileW, inH, 0.040)
	}
	p.oakTrim.addBox(0, bunkerY, frontZ-0.020, w-stileW*2, 0.056, 0.040)
	// Upper ice-bunker louvered service fascia across top 22%.
	bunkerH := ceilBot - (bunkerY + 0.028)
	bunkerCY := bunkerY + 0.028 + bunkerH*0.5
	p.oak.addBox(0, bunkerCY, frontZ-0.014, w-stileW*2, bunkerH, 0.026)
	for i := 0; i < 4; i++ {
		ly := bunkerY + 0.055 + float64(i)*(bunkerH-0.07)/3.0
		p.oakTrim.addBox(0, ly, frontZ+0.003, w-stileW*3.2, 0.014, 0.012)
	}
	// Brass pull knobs on upper ice-bunker panel.
	p.brass.addCylZT(mibxIdentityTransform(), -w*0.22, bunkerCY, frontZ, frontZ+0.022, 0.012, 0.015, 10)
	p.brass.addCylZT(mibxIdentityTransform(), w*0.22, bunkerCY, frontZ, frontZ+0.022, 0.012, 0.015, 10)

	// Galvanized zinc interior liner & overhead ice-bunker baffle.
	zBack := backZ + wallT + linerT*0.5
	zSpanD := inD - 0.042
	zMidZ := backZ + wallT + zSpanD*0.5
	p.zinc.addBox(0, floorTop+inH*0.5, zBack, inW, inH, linerT)
	p.zinc.addBox(-inW*0.5+linerT*0.5, floorTop+inH*0.5, zMidZ, linerT, inH, zSpanD)
	p.zinc.addBox(inW*0.5-linerT*0.5, floorTop+inH*0.5, zMidZ, linerT, inH, zSpanD)
	p.zinc.addBox(0, floorTop+linerT*0.5, zMidZ, inW, linerT, zSpanD)
	p.zinc.addBox(0, ceilBot-linerT*0.5, zMidZ, inW, linerT, zSpanD)
	p.zinc.addBox(0, bunkerY, zMidZ, inW-linerT*2, 0.024, zSpanD-0.03)

	// Twin frosted ice blocks inside overhead bunker.
	mibxAddIceBlock(p, -inW*0.24, bunkerY+0.014, zMidZ, inW*0.36, bunkerH*0.72, zSpanD*0.68, rng)
	mibxAddIceBlock(p, inW*0.24, bunkerY+0.014, zMidZ, inW*0.36, bunkerH*0.72, zSpanD*0.68, rng)

	// Three slatted wooden display shelves inside the lower glass-front dairy bay.
	displayH := bunkerY - 0.028 - floorTop
	shelfLevels := []float64{
		floorTop + displayH*0.26,
		floorTop + displayH*0.52,
		floorTop + displayH*0.77,
	}
	slatCount := 6
	for _, sy := range shelfLevels {
		// Side support cleats.
		p.oakTrim.addBox(-inW*0.5+0.020, sy-0.012, zMidZ, 0.022, 0.020, zSpanD-0.04)
		p.oakTrim.addBox(inW*0.5-0.020, sy-0.012, zMidZ, 0.022, 0.020, zSpanD-0.04)
		p.oakTrim.addBox(0, sy-0.012, zMidZ, 0.026, 0.020, zSpanD-0.04)
		// Parallel hardwood slats.
		for i := 0; i < slatCount; i++ {
			sz := backZ + wallT + 0.045 + float64(i)*(zSpanD-0.09)/float64(slatCount-1)
			p.oak.addBox(0, sy, sz, inW-0.028, 0.014, 0.038)
		}
	}

	// Interior milk bottles, cream jars & cheese wheels arranged on slatted shelves.
	bottleH := math.Min(0.20, displayH*0.16)
	bottleR := math.Min(0.033, inW*0.032)
	cols := 6
	for si, sy := range shelfLevels {
		for ci := 0; ci < cols; ci++ {
			t := (float64(ci) + 0.5) / float64(cols)
			bx := -inW*0.44 + t*(inW*0.88) + rng.rangeF(-0.012, 0.012)
			// Skip center mullion shadow zone slightly for natural spacing.
			if math.Abs(bx) < 0.055 {
				continue
			}
			bz := zMidZ + rng.rangeF(-0.06, 0.06)
			if si == 0 && ci >= cols-2 {
				// Round farmhouse cheese wheel on bottom-right shelf.
				if ci == cols-2 {
					p.cream.addCylY(bx+0.06, sy+0.007, sy+0.085, zMidZ, 0.095, 0.095, 14)
				}
				continue
			}
			mibxAddMilkBottle(p, bx, sy+0.007, bz, bottleH*rng.rangeF(0.92, 1.04), bottleR)
		}
	}

	// Double glazed oak doors (left door hinged at -X, right door hinged at +X).
	doorY0 := floorTop + 0.010
	doorY1 := bunkerY - 0.024
	doorH := doorY1 - doorY0
	doorCY := (doorY0 + doorY1) * 0.5
	doorGap := 0.010
	singleDoorW := (w - stileW*1.6 - doorGap) * 0.5
	doorT := 0.034
	frameW := math.Min(0.062, singleDoorW*0.16)
	doorAngle := open * (100.0 * math.Pi / 180.0)

	buildGlassDoor := func(side float64) {
		// side = -1 for left door (hinge on left), +1 for right door (hinge on right).
		doorCX := side * (doorGap*0.5 + singleDoorW*0.5)
		hingeX := side * (doorGap*0.5 + singleDoorW)
		rotAngle := side * doorAngle // left(-1): -doorAngle swings out; right(+1): +doorAngle swings out
		xf := mibxRotateY(hingeX, doorCY, frontZ+0.008, rotAngle)

		// Outer oak door frame (4 rails/stiles around glass cutout).
		p.oak.addBoxT(xf, doorCX-singleDoorW*0.5+frameW*0.5, doorCY, frontZ+doorT*0.5, frameW, doorH, doorT)
		p.oak.addBoxT(xf, doorCX+singleDoorW*0.5-frameW*0.5, doorCY, frontZ+doorT*0.5, frameW, doorH, doorT)
		p.oak.addBoxT(xf, doorCX, doorY1-frameW*0.5, frontZ+doorT*0.5, singleDoorW-frameW*2, frameW, doorT)
		p.oak.addBoxT(xf, doorCX, doorY0+frameW*0.5, frontZ+doorT*0.5, singleDoorW-frameW*2, frameW, doorT)
		// Horizontal muntin bar dividing upper and lower glass panes.
		p.oakTrim.addBoxT(xf, doorCX, doorCY, frontZ+doorT*0.5, singleDoorW-frameW*2, 0.028, doorT*0.78)
		// Clear glass pane set inside frame.
		glassW := singleDoorW - frameW*2 + 0.008
		glassH := doorH - frameW*2 + 0.008
		p.glass.addBoxT(xf, doorCX, doorCY, frontZ+doorT*0.5, glassW, glassH, 0.008)

		// Three cast-brass strap hinges along the outer door stile.
		leafLen := math.Min(0.095, singleDoorW*0.18)
		for _, frac := range []float64{0.14, 0.50, 0.86} {
			mibxAddBrassStrapHinge(p, xf, hingeX, doorY0+doorH*frac, frontZ+doorT, leafLen, side)
		}

		// Tall vertical brass pull handle & escutcheon near inner meeting stile.
		handleX := doorCX - side*(singleDoorW*0.5-frameW*0.52)
		p.brass.addBoxT(xf, handleX, doorCY, frontZ+doorT+0.005, 0.028, 0.22, 0.008)
		p.brass.addCylZT(xf, handleX, doorCY+0.08, frontZ+doorT+0.008, frontZ+doorT+0.042, 0.009, 0.008, 10)
		p.brass.addCylZT(xf, handleX, doorCY-0.08, frontZ+doorT+0.008, frontZ+doorT+0.042, 0.009, 0.008, 10)
		p.brass.addCylYT(xf, handleX, doorCY-0.095, doorCY+0.095, frontZ+doorT+0.042, 0.010, 0.010, 12)
	}

	buildGlassDoor(-1)
	buildGlassDoor(1)
}

// -----------------------------------------------------------------------------
// Style 3: Roadside Commercial Metal "ICE" Chest Merchandiser
// -----------------------------------------------------------------------------

func mibxBuildMerchandiser(w, d, h, open float64, rng *mibxRNG, p *mibxParts) {
	// Grounded on heavy galvanized steel skid rails touching y = 0.
	skidH := 0.042
	frontZ := d * 0.5
	backZ := -d * 0.5
	wallT := math.Min(0.062, math.Min(w, d)*0.085)

	// Slanted top profile: back is taller than front for ergonomic reach-in access.
	slopeDrop := math.Min(0.14, h*0.14)
	lidThick := 0.056
	bodyTopBack := h - lidThick
	bodyTopFront := bodyTopBack - slopeDrop
	baseY := skidH

	// Two steel skid rails + cross braces on ground at y = 0.
	for _, sz := range []float64{-d * 0.36, d * 0.36} {
		p.zinc.addBox(0, skidH*0.5, sz, w-0.08, skidH, 0.065)
	}
	for _, sx := range []float64{-w * 0.42, w * 0.42} {
		p.darkIron.addBox(sx, skidH*0.5, 0, 0.055, skidH, d-0.12)
	}

	// Lower compressor bay on right side (recessed behind louvered grille).
	compBayW := w * 0.28
	compBayH := (bodyTopFront - baseY) * 0.38
	compBayX := w*0.5 - compBayW*0.5 - 0.04
	compBayY := baseY + compBayH*0.5 + 0.02

	// Main insulated glossy-white steel chest walls (hollow top-loading cavity).
	// Bottom floor slab.
	p.steelWhite.addBox(0, baseY+wallT*0.5, 0, w, wallT, d)
	// Front wall (vertical up to bodyTopFront).
	p.steelWhite.addBox(0, baseY+(bodyTopFront-baseY)*0.5, frontZ-wallT*0.5, w, bodyTopFront-baseY, wallT)
	// Back wall (vertical up to bodyTopBack).
	p.steelWhite.addBox(0, baseY+(bodyTopBack-baseY)*0.5, backZ+wallT*0.5, w, bodyTopBack-baseY, wallT)
	// Left & right slanted side walls matching the top slope.
	p.steelWhite.addSlantedPrismT(mibxIdentityTransform(), -w*0.5, -w*0.5+wallT, backZ, frontZ, baseY, baseY, bodyTopBack, bodyTopFront)
	p.steelWhite.addSlantedPrismT(mibxIdentityTransform(), w*0.5-wallT, w*0.5, backZ, frontZ, baseY, baseY, bodyTopBack, bodyTopFront)

	// Corner rubber/steel vertical bumper trim strips.
	for _, sx := range []float64{-w*0.5 - 0.004, w*0.5 + 0.004} {
		p.darkIron.addBox(sx, baseY+(bodyTopFront-baseY)*0.5, frontZ-0.012, 0.016, bodyTopFront-baseY, 0.028)
		p.darkIron.addBox(sx, baseY+(bodyTopBack-baseY)*0.5, backZ+0.012, 0.016, bodyTopBack-baseY, 0.028)
	}

	// Classic blue graphic stripe wrapping front and sides.
	stripeY := baseY + (bodyTopFront-baseY)*0.68
	stripeH := math.Max(0.085, (bodyTopFront-baseY)*0.16)
	p.steelBlue.addBox(0, stripeY, frontZ+0.005, w+0.008, stripeH, 0.010)
	p.steelBlue.addBox(0, stripeY+stripeH*0.72, frontZ+0.004, w+0.006, stripeH*0.14, 0.008)
	p.steelBlue.addBox(0, stripeY-stripeH*0.72, frontZ+0.004, w+0.006, stripeH*0.14, 0.008)
	for _, side := range []float64{-1, 1} {
		p.steelBlue.addBox(side*(w*0.5+0.005), stripeY, 0, 0.010, stripeH, d-0.04)
	}

	// Bold 3D embossed geometric "ICE" sign lettering centered on the front panel.
	mibxAddICELettering(p, -w*0.12, stripeY, frontZ+0.014, math.Min(0.42, w*0.36), stripeH*0.76)

	// Louvered compressor vent grille on lower-right front panel.
	p.darkIron.addBox(compBayX, compBayY, frontZ+0.003, compBayW, compBayH, 0.010)
	// Subtle compressor cylinder silhouette behind louvers.
	p.darkIron.addCylY(compBayX-compBayW*0.18, compBayY-compBayH*0.38, compBayY+compBayH*0.28, frontZ-0.02, 0.042, 0.042, 10)
	louverCount := 7
	for i := 0; i < louverCount; i++ {
		ly := compBayY - compBayH*0.42 + float64(i)*(compBayH*0.84)/float64(louverCount-1)
		p.steelWhite.addBoxRot(compBayX, ly, frontZ+0.010, compBayW-0.022, 0.012, 0.018, 0.42, 0, 0)
	}
	// Louver frame trim.
	p.zinc.addBox(compBayX, compBayY+compBayH*0.5, frontZ+0.008, compBayW+0.012, 0.014, 0.014)
	p.zinc.addBox(compBayX, compBayY-compBayH*0.5, frontZ+0.008, compBayW+0.012, 0.014, 0.014)

	// Side brass meltwater drain spigot on lower left.
	p.brass.addCylX(-w*0.5-0.036, -w*0.5, baseY+0.08, 0.06, 0.012, 0.012, 10)
	p.brass.addCylY(-w*0.5-0.032, baseY+0.08, baseY+0.115, 0.06, 0.007, 0.007, 8)

	// Galvanized zinc interior liner & bottom floor grate inside the chest.
	inW := w - wallT*2
	inD := d - wallT*2
	linerT := 0.008
	inFloorY := baseY + wallT + linerT
	p.zinc.addBox(0, inFloorY-linerT*0.5, 0, inW, linerT, inD)
	p.zinc.addBox(0, inFloorY+(bodyTopFront-inFloorY)*0.5, frontZ-wallT-linerT*0.5, inW, bodyTopFront-inFloorY, linerT)
	p.zinc.addBox(0, inFloorY+(bodyTopBack-inFloorY)*0.5, backZ+wallT+linerT*0.5, inW, bodyTopBack-inFloorY, linerT)
	p.zinc.addSlantedPrismT(mibxIdentityTransform(), -inW*0.5, -inW*0.5+linerT, backZ+wallT, frontZ-wallT, inFloorY, inFloorY, bodyTopBack, bodyTopFront)
	p.zinc.addSlantedPrismT(mibxIdentityTransform(), inW*0.5-linerT, inW*0.5, backZ+wallT, frontZ-wallT, inFloorY, inFloorY, bodyTopBack, bodyTopFront)

	// Slatted bottom floor grate & stacked translucent ice blocks inside chest.
	grateY := inFloorY + 0.022
	for i := 0; i < 6; i++ {
		gz := backZ + wallT + 0.045 + float64(i)*(inD-0.09)/5.0
		p.zinc.addBox(0, grateY, gz, inW-0.03, 0.010, 0.022)
	}
	blockCols := 3
	blockRows := 2
	cellW := (inW - 0.08) / float64(blockCols)
	cellD := (inD - 0.08) / float64(blockRows)
	blockH := (bodyTopFront - grateY) * 0.48
	for r := 0; r < blockRows; r++ {
		for c := 0; c < blockCols; c++ {
			bx := -inW*0.5 + 0.04 + (float64(c)+0.5)*cellW + rng.rangeF(-0.01, 0.01)
			bz := backZ + wallT + 0.04 + (float64(r)+0.5)*cellD + rng.rangeF(-0.01, 0.01)
			mibxAddIceBlock(p, bx, grateY+0.006, bz, cellW*0.84, blockH*rng.rangeF(0.85, 1.05), cellD*0.82, rng)
			// Second stacked ice block on alternating slots.
			if (r+c)%2 == 0 {
				mibxAddIceBlock(p, bx+rng.rangeF(-0.015, 0.015), grateY+0.006+blockH*0.92, bz, cellW*0.76, blockH*0.62, cellD*0.74, rng)
			}
		}
	}

	// Slanted top-loading steel lid, hinged along rear top edge (pivots upward around X).
	hingeY := bodyTopBack + 0.006
	hingeZ := backZ + 0.012
	lidAngle := open * (72.0 * math.Pi / 180.0)
	xfLid := mibxRotateX(0, hingeY, hingeZ, -lidAngle)

	// Outer glossy-white slanted lid shell.
	p.steelWhite.addSlantedPrismT(xfLid, -w*0.5-0.010, w*0.5+0.010, backZ-0.006, frontZ+0.018,
		bodyTopBack, bodyTopFront, bodyTopBack+lidThick, bodyTopFront+lidThick)
	// Blue front trim lip on lid.
	p.steelBlue.addBoxT(xfLid, 0, bodyTopFront+lidThick*0.45, frontZ+0.022, w+0.022, lidThick*0.65, 0.010)
	// Dark rubber seal gasket under lid perimeter.
	p.darkIron.addSlantedPrismT(xfLid, -w*0.5+0.006, w*0.5-0.006, backZ+0.008, frontZ-0.004,
		bodyTopBack-0.010, bodyTopFront-0.010, bodyTopBack+0.002, bodyTopFront+0.002)
	// Inner zinc liner under lid.
	p.zinc.addSlantedPrismT(xfLid, -inW*0.48, inW*0.48, backZ+wallT, frontZ-wallT,
		bodyTopBack-0.008, bodyTopFront-0.008, bodyTopBack+0.004, bodyTopFront+0.004)

	// Heavy chrome/zinc front pull handle & padlock hasp on lid.
	handleY := bodyTopFront + lidThick*0.52
	p.zinc.addBoxT(xfLid, 0, handleY, frontZ+0.030, 0.24, 0.024, 0.010)
	p.zinc.addCylZT(xfLid, -0.095, handleY, frontZ+0.032, frontZ+0.064, 0.009, 0.009, 10)
	p.zinc.addCylZT(xfLid, 0.095, handleY, frontZ+0.032, frontZ+0.064, 0.009, 0.009, 10)
	p.zinc.addCylXT(xfLid, -0.105, 0.105, handleY, frontZ+0.064, 0.011, 0.011, 10)
	// Brass padlock hasp tab.
	p.brass.addBoxT(xfLid, 0.16, handleY-0.018, frontZ+0.026, 0.024, 0.048, 0.008)

	// Two heavy-duty rear strap hinges on back edge.
	for _, hx := range []float64{-w * 0.34, w * 0.34} {
		p.zinc.addCylX(hx-0.036, hx+0.036, hingeY, hingeZ-0.016, 0.011, 0.011, 10)
		p.zinc.addBox(hx, hingeY-0.038, backZ-0.006, 0.044, 0.064, 0.010)
		p.zinc.addBoxT(xfLid, hx, hingeY+lidThick+0.005, backZ+0.042, 0.044, 0.010, 0.072)
	}
}

// mibxAddICELettering builds clean 3D geometric "ICE" letters in white steel over the blue stripe.
func mibxAddICELettering(p *mibxParts, cx, cy, z, totalW, lh float64) {
	stroke := math.Max(0.012, lh*0.22)
	depth := 0.010
	gap := totalW * 0.08
	letW := (totalW - gap*2) / 3.0

	// 'I'
	ix := cx - letW - gap
	p.steelWhite.addBox(ix, cy, z, stroke, lh, depth)
	p.steelWhite.addBox(ix, cy+lh*0.5-stroke*0.5, z, letW*0.72, stroke, depth)
	p.steelWhite.addBox(ix, cy-lh*0.5+stroke*0.5, z, letW*0.72, stroke, depth)

	// 'C'
	cx2 := cx
	p.steelWhite.addBox(cx2-letW*0.5+stroke*0.5, cy, z, stroke, lh, depth)
	p.steelWhite.addBox(cx2, cy+lh*0.5-stroke*0.5, z, letW, stroke, depth)
	p.steelWhite.addBox(cx2, cy-lh*0.5+stroke*0.5, z, letW, stroke, depth)

	// 'E'
	ex := cx + letW + gap
	p.steelWhite.addBox(ex-letW*0.5+stroke*0.5, cy, z, stroke, lh, depth)
	p.steelWhite.addBox(ex, cy+lh*0.5-stroke*0.5, z, letW, stroke, depth)
	p.steelWhite.addBox(ex-letW*0.08, cy, z, letW*0.84, stroke, depth)
	p.steelWhite.addBox(ex, cy-lh*0.5+stroke*0.5, z, letW, stroke, depth)
}

// -----------------------------------------------------------------------------
// Scene Assembly & GLB Export
// -----------------------------------------------------------------------------

func mibxBuild(opts mibxOptions) (*scenemodel.Built, mibxReport, error) {
	w, d, h := mibxResolveDims(opts)
	rng := mibxNewRNG(opts.Seed)
	p := mibxNewParts()

	switch opts.Style {
	case "store":
		mibxBuildStore(w, d, h, opts.Open, rng, p)
	case "merchandiser":
		mibxBuildMerchandiser(w, d, h, opts.Open, rng, p)
	default:
		mibxBuildAntique(w, d, h, opts.Open, rng, p)
	}

	entries := []struct {
		spec mibxMatSpec
		sub  *mibxMesh
	}{
		{
			spec: mibxMatSpec{name: "GoldenOak", color: [4]float32{0.58, 0.37, 0.16, 1}, roughness: 0.50, metallic: 0.0, alphaMode: render3d.AlphaOpaque},
			sub:  p.oak,
		},
		{
			spec: mibxMatSpec{name: "OakTrim", color: [4]float32{0.42, 0.25, 0.11, 1}, roughness: 0.56, metallic: 0.0, alphaMode: render3d.AlphaOpaque},
			sub:  p.oakTrim,
		},
		{
			spec: mibxMatSpec{name: "BurnishedBrass", color: [4]float32{0.78, 0.60, 0.24, 1}, roughness: 0.26, metallic: 0.90, alphaMode: render3d.AlphaOpaque},
			sub:  p.brass,
		},
		{
			spec: mibxMatSpec{name: "GalvanizedZinc", color: [4]float32{0.72, 0.75, 0.78, 1}, roughness: 0.38, metallic: 0.82, alphaMode: render3d.AlphaOpaque},
			sub:  p.zinc,
		},
		{
			spec: mibxMatSpec{name: "FrostedIce", color: [4]float32{0.82, 0.94, 1.00, 0.68}, roughness: 0.10, metallic: 0.0, alphaMode: render3d.AlphaBlend, doubleSided: true},
			sub:  p.ice,
		},
		{
			spec: mibxMatSpec{name: "ClearGlass", color: [4]float32{0.86, 0.95, 0.98, 0.28}, roughness: 0.06, metallic: 0.0, alphaMode: render3d.AlphaBlend, doubleSided: true},
			sub:  p.glass,
		},
		{
			spec: mibxMatSpec{name: "PaintedSteelWhite", color: [4]float32{0.93, 0.94, 0.95, 1}, roughness: 0.24, metallic: 0.18, alphaMode: render3d.AlphaOpaque},
			sub:  p.steelWhite,
		},
		{
			spec: mibxMatSpec{name: "PaintedSteelBlue", color: [4]float32{0.11, 0.36, 0.74, 1}, roughness: 0.26, metallic: 0.22, alphaMode: render3d.AlphaOpaque},
			sub:  p.steelBlue,
		},
		{
			spec: mibxMatSpec{name: "DarkIron", color: [4]float32{0.14, 0.15, 0.17, 1}, roughness: 0.62, metallic: 0.55, alphaMode: render3d.AlphaOpaque},
			sub:  p.darkIron,
		},
		{
			spec: mibxMatSpec{name: "DairyCream", color: [4]float32{0.94, 0.90, 0.80, 1}, roughness: 0.42, metallic: 0.0, alphaMode: render3d.AlphaOpaque},
			sub:  p.cream,
		},
	}

	var parts []scenemodel.Part
	var matNames []string
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: e.spec.name,
			BaseColor: math3d.Vec4{
				X: e.spec.color[0],
				Y: e.spec.color[1],
				Z: e.spec.color[2],
				W: e.spec.color[3],
			},
			Roughness:   e.spec.roughness,
			Metallic:    e.spec.metallic,
			AlphaMode:   e.spec.alphaMode,
			DoubleSided: e.spec.doubleSided,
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
	node := scene3d.NewNode("icebox")
	if err := root.AddChild(node); err != nil {
		return nil, mibxReport{}, fmt.Errorf("gen mesh icebox: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"icebox": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "icebox",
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

	rep := mibxReport{
		Style:     opts.Style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Open:      opts.Open,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mibxCleanVec3(bMin),
		BoundsMax: mibxCleanVec3(bMax),
	}
	return built, rep, nil
}

func mibxCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mibxWriteGLB(outPath string, opts mibxOptions) (mibxReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mibxReport{}, errors.New("gen mesh icebox: output path is required")
	}

	built, rep, err := mibxBuild(opts)
	if err != nil {
		return mibxReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mibxReport{}, fmt.Errorf("gen mesh icebox: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mibxReport{}, fmt.Errorf("gen mesh icebox: mkdir: %w", err)
	}
	if err := mibxWriteFileAtomic(outPath, glbBytes); err != nil {
		return mibxReport{}, fmt.Errorf("gen mesh icebox: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mibxWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshicebox-*.tmp")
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
