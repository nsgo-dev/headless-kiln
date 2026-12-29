package meshfu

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

const (
	mflpmStyleRetro  = "retro"
	mflpmStyleModern = "modern"
	mflpmStyleEV     = "ev"

	mflpmMatEnamel     = "enamel"
	mflpmMatIndustrial = "industrial"
	mflpmMatCyber      = "cyber"
	mflpmMatWeathered  = "weathered"
	mflpmMatClean      = "clean"

	mflpmDefaultStyle = mflpmStyleRetro
	mflpmDefaultSeed  = int64(1)
	mflpmCylSegs      = 18
	mflpmTubeSegs     = 12
	mflpmGlobeSegs    = 20
)

var MeshfuelpumpCommand = &clikit.Command{
	Name:    "meshfuelpump",
	Summary: "Generate procedural gas station fuel pump and EV charger GLBs (retro, modern, ev)",
	Define:  mflpmDefine,
}

type mflpmOptions struct {
	style    string
	material string
	width    float64
	depth    float64
	height   float64
	lit      bool
	base     bool
	seed     int64
}

type mflpmReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Base      bool       `json:"base"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mflpmResult struct {
	clikit.Result
	mflpmReport
}

func mflpmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		lit      bool
		base     bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mflpmDefaultStyle, "fuel pump `style`: retro (1950s chrome glass-globe), modern (multi-grade digital dispenser), or ev (sci-fi EV/hydrogen fast charger)")
	fs.StringVar(&material, "material", "", "material finish `preset`: enamel, industrial, cyber, weathered, or clean (empty uses style default)")
	fs.Float64Var(&width, "width", 0, "optional target width along X in `meters` (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "optional target depth along Z in `meters` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "optional target height along Y in `meters` (0 uses style default)")
	fs.BoolVar(&lit, "lit", true, "enable glowing backlit price/charge readout display, grade buttons, and marquee crown globe")
	fs.BoolVar(&base, "base", true, "include concrete protective island curb base and safety bollards")
	fs.Int64Var(&seed, "seed", mflpmDefaultSeed, "deterministic PRNG `seed` for hose drape variation and readout accents")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh fuelpump takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh fuelpump needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case mflpmStyleRetro, mflpmStyleModern, mflpmStyleEV:
		default:
			return clikit.Usagef("-style must be retro, modern, or ev, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material == "" {
			material = mflpmDefaultMaterialForStyle(style)
		} else if !mflpmValidMaterial(material) {
			return clikit.Usagef("-material must be enamel, industrial, cyber, weathered, or clean, got %q", material)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := mflpmOptions{
			style:    style,
			material: material,
			width:    width,
			depth:    depth,
			height:   height,
			lit:      lit,
			base:     base,
			seed:     seed,
		}

		rep, err := mflpmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mflpmResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshfuelpump"},
			mflpmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2fm, lit=%t, base=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Height, rep.Depth, rep.Lit, rep.Base, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mflpmDefaultMaterialForStyle(style string) string {
	switch style {
	case mflpmStyleModern:
		return mflpmMatIndustrial
	case mflpmStyleEV:
		return mflpmMatCyber
	default:
		return mflpmMatEnamel
	}
}

func mflpmValidMaterial(mat string) bool {
	switch mat {
	case mflpmMatEnamel, mflpmMatIndustrial, mflpmMatCyber, mflpmMatWeathered, mflpmMatClean:
		return true
	default:
		return false
	}
}

// 3D vector math helpers.

type mflpmVec3 struct {
	x, y, z float64
}

func mflpmAdd3(a, b mflpmVec3) mflpmVec3 {
	return mflpmVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mflpmSub3(a, b mflpmVec3) mflpmVec3 {
	return mflpmVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mflpmScale3(v mflpmVec3, s float64) mflpmVec3 {
	return mflpmVec3{v.x * s, v.y * s, v.z * s}
}

func mflpmDot3(a, b mflpmVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mflpmCross3(a, b mflpmVec3) mflpmVec3 {
	return mflpmVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mflpmLen3(v mflpmVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mflpmNormalize3(v mflpmVec3) mflpmVec3 {
	l := mflpmLen3(v)
	if l < 1e-12 {
		return mflpmVec3{0, 1, 0}
	}
	return mflpmVec3{v.x / l, v.y / l, v.z / l}
}

func mflpmBasisFromDir(dir, hint mflpmVec3) (mflpmVec3, mflpmVec3, mflpmVec3) {
	d := mflpmNormalize3(dir)
	h := hint
	if math.Abs(mflpmDot3(d, mflpmNormalize3(h))) > 0.94 {
		h = mflpmVec3{1, 0, 0}
		if math.Abs(d.x) > 0.94 {
			h = mflpmVec3{0, 0, 1}
		}
	}
	u := mflpmNormalize3(mflpmCross3(h, d))
	v := mflpmNormalize3(mflpmCross3(d, u))
	return u, v, d
}

func mflpmCubicBezier(p0, p1, p2, p3 mflpmVec3, t float64) mflpmVec3 {
	u := 1.0 - t
	b0 := u * u * u
	b1 := 3.0 * u * u * t
	b2 := 3.0 * u * t * t
	b3 := t * t * t
	return mflpmVec3{
		x: b0*p0.x + b1*p1.x + b2*p2.x + b3*p3.x,
		y: b0*p0.y + b1*p1.y + b2*p2.y + b3*p3.y,
		z: b0*p0.z + b1*p1.z + b2*p2.z + b3*p3.z,
	}
}

// mflpmRNG is a deterministic splitmix64 PRNG so geometry is identical across architectures.
type mflpmRNG struct {
	state uint64
}

func mflpmNewRNG(seed int64) *mflpmRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mflpmRNG{state: s}
}

func (r *mflpmRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mflpmRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mflpmRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// mflpmSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mflpmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mflpmSubmesh) addVertex(p, n mflpmVec3, u, v float64) uint32 {
	n = mflpmNormalize3(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mflpmSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mflpmSubmesh) addQuad(p0, p1, p2, p3, n mflpmVec3, uScale, vScale float64) {
	e1 := mflpmSub3(p1, p0)
	e2 := mflpmSub3(p2, p0)
	if mflpmDot3(mflpmCross3(e1, e2), n) < 0 {
		p1, p3 = p3, p1
	}
	v0 := m.addVertex(p0, n, 0, 0)
	v1 := m.addVertex(p1, n, uScale, 0)
	v2 := m.addVertex(p2, n, uScale, vScale)
	v3 := m.addVertex(p3, n, 0, vScale)
	m.addTri(v0, v1, v2)
	m.addTri(v0, v2, v3)
}

func (m *mflpmSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mflpmVec3{x0, y0, z1}, mflpmVec3{x1, y0, z1}, mflpmVec3{x1, y1, z1}, mflpmVec3{x0, y1, z1}, mflpmVec3{0, 0, 1}, sx, sy)
	// -Z back
	m.addQuad(mflpmVec3{x1, y0, z0}, mflpmVec3{x0, y0, z0}, mflpmVec3{x0, y1, z0}, mflpmVec3{x1, y1, z0}, mflpmVec3{0, 0, -1}, sx, sy)
	// +X right
	m.addQuad(mflpmVec3{x1, y0, z1}, mflpmVec3{x1, y0, z0}, mflpmVec3{x1, y1, z0}, mflpmVec3{x1, y1, z1}, mflpmVec3{1, 0, 0}, sz, sy)
	// -X left
	m.addQuad(mflpmVec3{x0, y0, z0}, mflpmVec3{x0, y0, z1}, mflpmVec3{x0, y1, z1}, mflpmVec3{x0, y1, z0}, mflpmVec3{-1, 0, 0}, sz, sy)
	// +Y top
	m.addQuad(mflpmVec3{x0, y1, z1}, mflpmVec3{x1, y1, z1}, mflpmVec3{x1, y1, z0}, mflpmVec3{x0, y1, z0}, mflpmVec3{0, 1, 0}, sx, sz)
	// -Y bottom
	m.addQuad(mflpmVec3{x0, y0, z0}, mflpmVec3{x1, y0, z0}, mflpmVec3{x1, y0, z1}, mflpmVec3{x0, y0, z1}, mflpmVec3{0, -1, 0}, sx, sz)
}

// addChamferBox builds a box with chamfered vertical edges along X/Z for cabinets and curbs.
func (m *mflpmSubmesh) addChamferBox(cx, cy, cz, sx, sy, sz, chamfer float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	c := math.Min(chamfer, math.Min(sx, sz)*0.35)
	if c <= 1e-4 {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	y0, y1 := cy-hy, cy+hy

	// 8 octagon points in XZ plane counter-clockwise from +Z/+X.
	pts := [8][2]float64{
		{cx + hx - c, cz + hz},
		{cx + hx, cz + hz - c},
		{cx + hx, cz - hz + c},
		{cx + hx - c, cz - hz},
		{cx - hx + c, cz - hz},
		{cx - hx, cz - hz + c},
		{cx - hx, cz + hz - c},
		{cx - hx + c, cz + hz},
	}

	// Side faces.
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		p0 := mflpmVec3{pts[i][0], y0, pts[i][1]}
		p1 := mflpmVec3{pts[j][0], y0, pts[j][1]}
		p2 := mflpmVec3{pts[j][0], y1, pts[j][1]}
		p3 := mflpmVec3{pts[i][0], y1, pts[i][1]}
		dx := pts[j][0] - pts[i][0]
		dz := pts[j][1] - pts[i][1]
		segLen := math.Hypot(dx, dz)
		n := mflpmNormalize3(mflpmVec3{dz, 0, -dx})
		// Ensure outward normal points away from center.
		mid := mflpmVec3{(p0.x+p1.x)*0.5 - cx, 0, (p0.z+p1.z)*0.5 - cz}
		if mflpmDot3(n, mid) < 0 {
			n = mflpmScale3(n, -1)
		}
		m.addQuad(p0, p1, p2, p3, n, segLen, sy)
	}

	// Top cap fan.
	topC := m.addVertex(mflpmVec3{cx, y1, cz}, mflpmVec3{0, 1, 0}, 0.5, 0.5)
	topRing := make([]uint32, 8)
	for i := 0; i < 8; i++ {
		u := (pts[i][0]-cx)/sx + 0.5
		v := (pts[i][1]-cz)/sz + 0.5
		topRing[i] = m.addVertex(mflpmVec3{pts[i][0], y1, pts[i][1]}, mflpmVec3{0, 1, 0}, u, v)
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		// Check winding for +Y normal.
		e1 := mflpmVec3{pts[i][0] - cx, 0, pts[i][1] - cz}
		e2 := mflpmVec3{pts[j][0] - cx, 0, pts[j][1] - cz}
		if mflpmCross3(e1, e2).y >= 0 {
			m.addTri(topC, topRing[i], topRing[j])
		} else {
			m.addTri(topC, topRing[j], topRing[i])
		}
	}

	// Bottom cap fan.
	botC := m.addVertex(mflpmVec3{cx, y0, cz}, mflpmVec3{0, -1, 0}, 0.5, 0.5)
	botRing := make([]uint32, 8)
	for i := 0; i < 8; i++ {
		u := (pts[i][0]-cx)/sx + 0.5
		v := (pts[i][1]-cz)/sz + 0.5
		botRing[i] = m.addVertex(mflpmVec3{pts[i][0], y0, pts[i][1]}, mflpmVec3{0, -1, 0}, u, v)
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		e1 := mflpmVec3{pts[i][0] - cx, 0, pts[i][1] - cz}
		e2 := mflpmVec3{pts[j][0] - cx, 0, pts[j][1] - cz}
		if mflpmCross3(e1, e2).y <= 0 {
			m.addTri(botC, botRing[i], botRing[j])
		} else {
			m.addTri(botC, botRing[j], botRing[i])
		}
	}
}

// addCylinder creates a capped or open cylinder/frustum between p0 and p1.
func (m *mflpmSubmesh) addCylinder(p0, p1 mflpmVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mflpmSub3(p1, p0)
	length := mflpmLen3(axis)
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	u, v, d := mflpmBasisFromDir(axis, mflpmVec3{0, 1, 0})
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mflpmAdd3(mflpmScale3(u, ca), mflpmScale3(v, sa))
		n := mflpmNormalize3(mflpmAdd3(radial, mflpmScale3(d, slope)))
		q0 := mflpmAdd3(p0, mflpmScale3(radial, r0))
		q1 := mflpmAdd3(p1, mflpmScale3(radial, r1))
		tu := float64(i) / float64(segs)
		ring0[i] = m.addVertex(q0, n, tu, 0)
		ring1[i] = m.addVertex(q1, n, tu, length)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mflpmScale3(d, -1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mflpmAdd3(mflpmScale3(u, ca), mflpmScale3(v, sa))
			q := mflpmAdd3(p0, mflpmScale3(radial, r0))
			capRing[i] = m.addVertex(q, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capRing[j], capRing[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := m.addVertex(p1, d, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mflpmAdd3(mflpmScale3(u, ca), mflpmScale3(v, sa))
			q := mflpmAdd3(p1, mflpmScale3(radial, r1))
			capRing[i] = m.addVertex(q, d, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capRing[i], capRing[j])
		}
	}
}

// addEllipsoid creates a UV ellipsoid centered at c with radii (rx, ry, rz).
func (m *mflpmSubmesh) addEllipsoid(c mflpmVec3, rx, ry, rz float64, segs, rings int) {
	if rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	if rings < 6 {
		rings = 6
	}
	grid := make([][]uint32, rings+1)
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[j] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := 2.0 * math.Pi * u
			st, ct := math.Sin(theta), math.Cos(theta)
			lx, ly, lz := sp*ct, cp, sp*st
			p := mflpmVec3{c.x + rx*lx, c.y + ry*ly, c.z + rz*lz}
			n := mflpmNormalize3(mflpmVec3{lx / rx, ly / ry, lz / rz})
			grid[j][i] = m.addVertex(p, n, u, v)
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := grid[j][i]
			b := grid[j+1][i]
			cIdx := grid[j+1][i+1]
			d := grid[j][i+1]
			if j > 0 {
				m.addTri(a, d, cIdx)
			}
			if j < rings-1 {
				m.addTri(a, cIdx, b)
			}
		}
	}
}

// addTube sweeps a circular cross-section along a polyline using parallel-transport frames.
func (m *mflpmSubmesh) addTube(pts []mflpmVec3, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	nPts := len(pts)
	tangents := make([]mflpmVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t mflpmVec3
		switch i {
		case 0:
			t = mflpmSub3(pts[1], pts[0])
		case nPts - 1:
			t = mflpmSub3(pts[nPts-1], pts[nPts-2])
		default:
			t = mflpmSub3(pts[i+1], pts[i-1])
		}
		tangents[i] = mflpmNormalize3(t)
	}

	uVec, vVec, _ := mflpmBasisFromDir(tangents[0], mflpmVec3{0, 1, 0})
	rings := make([][]uint32, nPts)
	dist := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			dist += mflpmLen3(mflpmSub3(pts[i], pts[i-1]))
			t := tangents[i]
			// Parallel transport uVec onto plane perpendicular to t.
			uProj := mflpmSub3(uVec, mflpmScale3(t, mflpmDot3(uVec, t)))
			if mflpmLen3(uProj) < 1e-6 {
				uVec, vVec, _ = mflpmBasisFromDir(t, mflpmVec3{0, 1, 0})
			} else {
				uVec = mflpmNormalize3(uProj)
				vVec = mflpmNormalize3(mflpmCross3(t, uVec))
			}
		}
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mflpmAdd3(mflpmScale3(uVec, ca), mflpmScale3(vVec, sa))
			p := mflpmAdd3(pts[i], mflpmScale3(radial, radius))
			ring[s] = m.addVertex(p, radial, float64(s)/float64(segs), dist)
		}
		rings[i] = ring
	}
	for i := 0; i < nPts-1; i++ {
		for s := 0; s < segs; s++ {
			a := rings[i][s]
			b := rings[i][s+1]
			c := rings[i+1][s+1]
			d := rings[i+1][s]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}

	if capEnds {
		// Start cap.
		nStart := mflpmScale3(tangents[0], -1)
		u0, v0, _ := mflpmBasisFromDir(tangents[0], mflpmVec3{0, 1, 0})
		c0 := m.addVertex(pts[0], nStart, 0.5, 0.5)
		cap0 := make([]uint32, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mflpmAdd3(mflpmScale3(u0, ca), mflpmScale3(v0, sa))
			cap0[s] = m.addVertex(mflpmAdd3(pts[0], mflpmScale3(radial, radius)), nStart, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(c0, cap0[(s+1)%segs], cap0[s])
		}

		// End cap.
		last := nPts - 1
		nEnd := tangents[last]
		u1, v1, _ := mflpmBasisFromDir(tangents[last], mflpmVec3{0, 1, 0})
		c1 := m.addVertex(pts[last], nEnd, 0.5, 0.5)
		cap1 := make([]uint32, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mflpmAdd3(mflpmScale3(u1, ca), mflpmScale3(v1, sa))
			cap1[s] = m.addVertex(mflpmAdd3(pts[last], mflpmScale3(radial, radius)), nEnd, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(c1, cap1[s], cap1[(s+1)%segs])
		}
	}
}

// addTorus adds a torus ring centered at c with normal axis along Z (for globe bezels & rings).
func (m *mflpmSubmesh) addTorusZ(c mflpmVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 0 || minorR <= 0 {
		return
	}
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			p := mflpmVec3{c.x + r*ct, c.y + r*st, c.z + minorR*sp}
			n := mflpmNormalize3(mflpmVec3{cp * ct, cp * st, sp})
			grid[i][j] = m.addVertex(p, n, u, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			cIdx := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addTri(a, b, cIdx)
			m.addTri(a, cIdx, d)
		}
	}
}

func (m *mflpmSubmesh) translateY(dy float64) {
	fdy := float32(dy)
	for i := range m.positions {
		m.positions[i].Y += fdy
	}
}

func (m *mflpmSubmesh) scaleAxes(sx, sy, sz float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range m.positions {
		m.positions[i].X = float32(float64(m.positions[i].X) * sx)
		m.positions[i].Y = float32(float64(m.positions[i].Y) * sy)
		m.positions[i].Z = float32(float64(m.positions[i].Z) * sz)

		n := mflpmNormalize3(mflpmVec3{
			x: float64(m.normals[i].X) * invX,
			y: float64(m.normals[i].Y) * invY,
			z: float64(m.normals[i].Z) * invZ,
		})
		m.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	}
}

// mflpmMaterials holds the distinct PBR submeshes of the fuel pump assembly.
type mflpmMaterials struct {
	body      *mflpmSubmesh
	accent    *mflpmSubmesh
	chrome    *mflpmSubmesh
	darkMetal *mflpmSubmesh
	rubber    *mflpmSubmesh
	concrete  *mflpmSubmesh
	glass     *mflpmSubmesh
	display   *mflpmSubmesh
	marquee   *mflpmSubmesh
	indicator *mflpmSubmesh
}

func mflpmNewMaterials() *mflpmMaterials {
	return &mflpmMaterials{
		body:      &mflpmSubmesh{},
		accent:    &mflpmSubmesh{},
		chrome:    &mflpmSubmesh{},
		darkMetal: &mflpmSubmesh{},
		rubber:    &mflpmSubmesh{},
		concrete:  &mflpmSubmesh{},
		glass:     &mflpmSubmesh{},
		display:   &mflpmSubmesh{},
		marquee:   &mflpmSubmesh{},
		indicator: &mflpmSubmesh{},
	}
}

func (m *mflpmMaterials) all() []*mflpmSubmesh {
	return []*mflpmSubmesh{
		m.body, m.accent, m.chrome, m.darkMetal, m.rubber,
		m.concrete, m.glass, m.display, m.marquee, m.indicator,
	}
}

func (m *mflpmMaterials) bounds() ([3]float64, [3]float64, bool) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVerts := false
	for _, s := range m.all() {
		for _, v := range s.positions {
			hasVerts = true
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
	return bMin, bMax, hasVerts
}

// Shared sub-component builders.

// mflpmBuildIslandCurb constructs a rounded-end concrete protective island curb base with flanking safety bollards.
func mflpmBuildIslandCurb(mats *mflpmMaterials, width, depth, height float64, bollardX float64, style string, rng *mflpmRNG) {
	endR := depth * 0.5
	innerW := math.Max(0.12, width-depth)

	// Center rectangular slab + rounded semi-cylindrical ends.
	mats.concrete.addBox(0, height*0.5, 0, innerW, height, depth)
	mats.concrete.addCylinder(mflpmVec3{-innerW * 0.5, 0, 0}, mflpmVec3{-innerW * 0.5, height, 0}, endR, endR, mflpmCylSegs, true, true)
	mats.concrete.addCylinder(mflpmVec3{innerW * 0.5, 0, 0}, mflpmVec3{innerW * 0.5, height, 0}, endR, endR, mflpmCylSegs, true, true)

	// Upper beveled concrete lip/coping rim.
	lipH := height * 0.22
	lipInset := 0.025
	mats.concrete.addBox(0, height+lipH*0.5, 0, innerW, lipH, depth-lipInset*2)
	mats.concrete.addCylinder(mflpmVec3{-innerW * 0.5, height, 0}, mflpmVec3{-innerW * 0.5, height + lipH, 0}, endR-lipInset, endR-lipInset-0.015, mflpmCylSegs, false, true)
	mats.concrete.addCylinder(mflpmVec3{innerW * 0.5, height, 0}, mflpmVec3{innerW * 0.5, height + lipH, 0}, endR-lipInset, endR-lipInset-0.015, mflpmCylSegs, false, true)

	// Protective steel crash bollards at both ends of the island.
	topY := height + lipH
	jitter := rng.rangeF(-0.012, 0.012)
	for _, side := range []float64{-1.0, 1.0} {
		bx := side * (bollardX + jitter*side)
		switch style {
		case mflpmStyleEV:
			// Low-profile angled sci-fi crash bollard with glowing cap ring.
			bh := 0.62
			br := 0.055
			mats.darkMetal.addCylinder(mflpmVec3{bx, topY, 0}, mflpmVec3{bx, topY + 0.05, 0}, br*1.38, br*1.25, mflpmCylSegs, true, true)
			mats.accent.addCylinder(mflpmVec3{bx, topY + 0.05, 0}, mflpmVec3{bx, topY + bh - 0.06, 0}, br, br*0.92, mflpmCylSegs, false, true)
			mats.indicator.addCylinder(mflpmVec3{bx, topY + bh - 0.06, 0}, mflpmVec3{bx, topY + bh - 0.02, 0}, br*0.95, br*0.95, mflpmCylSegs, false, false)
			mats.chrome.addEllipsoid(mflpmVec3{bx, topY + bh - 0.02, 0}, br*0.92, 0.032, br*0.92, 14, 8)
		default:
			// Classic painted steel safety pipe bollard with collar & domed cap.
			bh := 0.74
			br := 0.052
			mats.darkMetal.addCylinder(mflpmVec3{bx, topY, 0}, mflpmVec3{bx, topY + 0.04, 0}, br*1.35, br*1.25, mflpmCylSegs, true, true)
			mats.accent.addCylinder(mflpmVec3{bx, topY + 0.04, 0}, mflpmVec3{bx, topY + bh - 0.14, 0}, br, br, mflpmCylSegs, false, false)
			// Reflective chrome/white band near top.
			mats.chrome.addCylinder(mflpmVec3{bx, topY + bh - 0.14, 0}, mflpmVec3{bx, topY + bh - 0.07, 0}, br*1.02, br*1.02, mflpmCylSegs, false, false)
			mats.accent.addCylinder(mflpmVec3{bx, topY + bh - 0.07, 0}, mflpmVec3{bx, topY + bh, 0}, br, br, mflpmCylSegs, false, true)
			mats.accent.addEllipsoid(mflpmVec3{bx, topY + bh, 0}, br, br*0.75, br, 14, 8)
		}
	}
}

// mflpmBuildFuelNozzle builds a holstered cast-metal fuel nozzle grip with spout, trigger guard, and lever.
// side is +1 for right side (+X) or -1 for left side (-X).
func mflpmBuildFuelNozzle(mats *mflpmMaterials, anchor mflpmVec3, side float64) mflpmVec3 {
	// Holster pocket / mounting boot housing.
	mats.darkMetal.addBox(anchor.x-side*0.025, anchor.y+0.04, anchor.z, 0.06, 0.24, 0.12)
	// Lift-to-start actuator paddle inside holster.
	mats.chrome.addBox(anchor.x+side*0.008, anchor.y-0.05, anchor.z, 0.014, 0.07, 0.075)

	// Nozzle main body block angled slightly upward into holster.
	bodyX := anchor.x + side*0.032
	mats.chrome.addBox(bodyX, anchor.y+0.02, anchor.z, 0.052, 0.12, 0.056)
	// Rubber scuff guard boot around grip.
	mats.rubber.addBox(bodyX+side*0.016, anchor.y-0.02, anchor.z, 0.044, 0.11, 0.062)

	// Curved metal spout tucked upward into holster receiver.
	spoutBase := mflpmVec3{bodyX, anchor.y + 0.075, anchor.z}
	spoutTip := mflpmVec3{anchor.x - side*0.015, anchor.y + 0.195, anchor.z}
	mats.chrome.addCylinder(spoutBase, spoutTip, 0.014, 0.011, 12, true, true)
	// Spout retainer spring collar.
	mats.darkMetal.addCylinder(spoutBase, mflpmVec3{bodyX - side*0.008, anchor.y + 0.105, anchor.z}, 0.020, 0.018, 12, true, true)

	// Trigger guard loop & squeeze lever on outer side.
	guardX := bodyX + side*0.048
	mats.chrome.addBox(guardX, anchor.y-0.035, anchor.z, 0.012, 0.095, 0.024)
	mats.chrome.addBox(bodyX+side*0.028, anchor.y+0.012, anchor.z, 0.048, 0.012, 0.024)
	mats.chrome.addBox(bodyX+side*0.028, anchor.y-0.082, anchor.z, 0.048, 0.012, 0.024)
	// Trigger lever.
	mats.darkMetal.addBox(bodyX+side*0.036, anchor.y-0.036, anchor.z, 0.010, 0.072, 0.016)

	// Swivel brass/chrome hose coupling at bottom of nozzle handle.
	swivelTop := mflpmVec3{bodyX + side*0.01, anchor.y - 0.08, anchor.z}
	swivelBot := mflpmVec3{bodyX + side*0.015, anchor.y - 0.135, anchor.z}
	mats.chrome.addCylinder(swivelTop, swivelBot, 0.020, 0.017, 12, true, true)
	return swivelBot
}

// mflpmBuildEVCoupler builds a sleek sci-fi EV/Hydrogen fast-charging coupler grip docked in an illuminated holster.
func mflpmBuildEVCoupler(mats *mflpmMaterials, anchor mflpmVec3, side float64) mflpmVec3 {
	// Recessed charging holster dock with glowing status ring.
	mats.darkMetal.addChamferBox(anchor.x-side*0.02, anchor.y+0.03, anchor.z, 0.075, 0.24, 0.14, 0.016)
	mats.indicator.addBox(anchor.x+side*0.016, anchor.y+0.03, anchor.z, 0.008, 0.19, 0.10)

	// Ergonomic coupler plug nose docked inward.
	plugStart := mflpmVec3{anchor.x - side*0.01, anchor.y + 0.08, anchor.z}
	plugEnd := mflpmVec3{anchor.x + side*0.055, anchor.y + 0.06, anchor.z}
	mats.darkMetal.addCylinder(plugStart, plugEnd, 0.034, 0.038, 16, true, true)
	// Metallic cooling fin band on coupler head.
	mats.chrome.addCylinder(
		mflpmVec3{anchor.x + side*0.022, anchor.y + 0.07, anchor.z},
		mflpmVec3{anchor.x + side*0.042, anchor.y + 0.064, anchor.z},
		0.040, 0.040, 16, false, false,
	)

	// Angled rubberized grip handle descending from coupler head.
	gripTop := mflpmVec3{anchor.x + side*0.052, anchor.y + 0.055, anchor.z}
	gripBot := mflpmVec3{anchor.x + side*0.072, anchor.y - 0.115, anchor.z}
	mats.rubber.addCylinder(gripTop, gripBot, 0.026, 0.023, 14, true, true)
	// Illuminated charge lock strip along grip spine.
	mats.indicator.addBox(anchor.x+side*0.086, anchor.y-0.025, anchor.z, 0.008, 0.095, 0.014)

	// Heavy strain-relief boot at base of coupler grip.
	bootEnd := mflpmVec3{anchor.x + side*0.075, anchor.y - 0.175, anchor.z}
	mats.darkMetal.addCylinder(gripBot, bootEnd, 0.024, 0.020, 12, true, true)
	return bootEnd
}

// mflpmAddHoseArc sweeps a smooth cubic Bezier rubber hose from start to end with realistic gravity sag.
func mflpmAddHoseArc(mats *mflpmMaterials, start, end mflpmVec3, side, sagDrop, outBow, radius float64, steps int) {
	if steps < 12 {
		steps = 12
	}
	lowY := math.Min(start.y, end.y) - sagDrop
	p1 := mflpmVec3{
		x: start.x + side*outBow*0.85,
		y: lowY + sagDrop*0.18,
		z: start.z + 0.04,
	}
	p2 := mflpmVec3{
		x: end.x + side*outBow,
		y: lowY,
		z: end.z + 0.05,
	}
	pts := make([]mflpmVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		pts[i] = mflpmCubicBezier(start, p1, p2, end, t)
	}
	mats.rubber.addTube(pts, radius, mflpmTubeSegs, true)
}

// mflpmBuildCardReader adds a contactless tap pad, card insertion slot, keypad, and receipt dispenser on a face.
// faceZ is the Z coordinate of the front/back face; normalZ is +1 (front) or -1 (back).
func mflpmBuildCardReader(mats *mflpmMaterials, cx, cy, faceZ, normalZ float64) {
	// Recessed payment bezel backing.
	mats.darkMetal.addBox(cx, cy, faceZ+normalZ*0.012, 0.19, 0.17, 0.024)
	// Card reader slot with chrome lip and green LED.
	slotX := cx + normalZ*0.048
	mats.chrome.addBox(slotX, cy+0.036, faceZ+normalZ*0.028, 0.068, 0.028, 0.014)
	mats.darkMetal.addBox(slotX, cy+0.036, faceZ+normalZ*0.036, 0.054, 0.008, 0.006)
	mats.indicator.addBox(slotX, cy+0.056, faceZ+normalZ*0.028, 0.032, 0.007, 0.008)

	// 3x4 PIN keypad buttons.
	padX := cx - normalZ*0.036
	for row := 0; row < 4; row++ {
		for col := 0; col < 3; col++ {
			bx := padX + float64(col-1)*0.024
			by := cy + 0.038 - float64(row)*0.024
			mats.chrome.addBox(bx, by, faceZ+normalZ*0.027, 0.016, 0.016, 0.008)
		}
	}

	// Receipt dispenser chute below card slot.
	mats.chrome.addBox(slotX, cy-0.042, faceZ+normalZ*0.026, 0.064, 0.022, 0.010)
	mats.darkMetal.addBox(slotX, cy-0.042, faceZ+normalZ*0.032, 0.048, 0.006, 0.006)
}

// mflpmBuildGradeButtons adds 3 octane grade selector push-buttons (Regular, Midgrade, Premium) across a face.
func mflpmBuildGradeButtons(mats *mflpmMaterials, cx, cy, faceZ, normalZ, spanW float64, rng *mflpmRNG) {
	spacing := spanW / 3.0
	btnW := spacing * 0.72
	btnH := 0.095
	activeIdx := int(rng.nextU64() % 3)

	for i := 0; i < 3; i++ {
		bx := cx + (float64(i)-1.0)*spacing
		// Dark bezel frame.
		mats.darkMetal.addBox(bx, cy, faceZ+normalZ*0.012, btnW+0.016, btnH+0.016, 0.024)
		// Raised grade push-button.
		if i == activeIdx {
			mats.indicator.addBox(bx, cy, faceZ+normalZ*0.026, btnW, btnH, 0.016)
		} else {
			mats.accent.addBox(bx, cy, faceZ+normalZ*0.024, btnW, btnH, 0.014)
		}
		// Small backlit octane badge strip at top of each button.
		mats.indicator.addBox(bx, cy+btnH*0.26, faceZ+normalZ*0.034, btnW*0.72, 0.018, 0.006)
	}
}

// Style 1: 1950s Retro Chrome & Enamel Glass-Globe Fuel Pump.

func mflpmBuildRetro(mats *mflpmMaterials, opts mflpmOptions, rng *mflpmRNG) {
	baseY := 0.0
	if opts.base {
		curbH := 0.15
		mflpmBuildIslandCurb(mats, 1.56, 0.88, curbH, 0.60, opts.style, rng)
		baseY = curbH + curbH*0.22
	}

	// Cast-iron stepped pedestal plinth.
	plinthH := 0.14
	mats.darkMetal.addChamferBox(0, baseY+plinthH*0.5, 0, 0.64, plinthH, 0.48, 0.06)
	mats.chrome.addChamferBox(0, baseY+plinthH+0.014, 0, 0.60, 0.028, 0.44, 0.055)

	// Main rounded-corner sheet-metal enamel cabinet.
	cabY0 := baseY + plinthH + 0.028
	cabH := 1.48
	cabW := 0.56
	cabD := 0.42
	mats.body.addChamferBox(0, cabY0+cabH*0.5, 0, cabW, cabH, cabD, 0.075)

	// Lower accent enamel waist band & chrome spear moldings on front and back.
	for _, nz := range []float64{1.0, -1.0} {
		faceZ := nz * cabD * 0.5
		// Stamped lower door panel.
		mats.accent.addChamferBox(0, cabY0+0.36, faceZ+nz*0.012, cabW*0.76, 0.56, 0.024, 0.03)
		// Twin horizontal chrome bumper strips across waist.
		mats.chrome.addBox(0, cabY0+0.69, faceZ+nz*0.018, cabW*0.86, 0.022, 0.020)
		mats.chrome.addBox(0, cabY0+0.73, faceZ+nz*0.018, cabW*0.82, 0.016, 0.018)
		// Vintage brand emblem shield on lower door.
		mats.chrome.addEllipsoid(mflpmVec3{0, cabY0 + 0.38, faceZ + nz*0.026}, 0.095, 0.075, 0.014, 16, 10)
		mats.marquee.addEllipsoid(mflpmVec3{0, cabY0 + 0.38, faceZ + nz*0.034}, 0.075, 0.058, 0.010, 14, 8)

		// Recessed price/gallon mechanical roller-drum register window.
		winY := cabY0 + 1.08
		winW, winH := 0.36, 0.32
		// Outer chrome bezel frame.
		mats.chrome.addChamferBox(0, winY, faceZ+nz*0.016, winW+0.05, winH+0.05, 0.032, 0.025)
		// Backlit register dial backing.
		mats.display.addBox(0, winY, faceZ+nz*0.024, winW-0.01, winH-0.01, 0.010)

		// Horizontal chrome divider bars between "$ Sale", "Gallons", and "Cents/Gal" drums.
		mats.darkMetal.addBox(0, winY+0.055, faceZ+nz*0.031, winW-0.02, 0.012, 0.008)
		mats.darkMetal.addBox(0, winY-0.055, faceZ+nz*0.031, winW-0.02, 0.012, 0.008)

		// Individual mechanical number roller drums (seed varies slight vertical offset).
		for row := 0; row < 3; row++ {
			ry := winY + 0.10 - float64(row)*0.10
			for d := 0; d < 4; d++ {
				dx := -0.095 + float64(d)*0.063
				rShift := rng.rangeF(-0.004, 0.004)
				mats.chrome.addBox(dx, ry+rShift, faceZ+nz*0.032, 0.044, 0.052, 0.010)
			}
		}

		// Protective clear glass cover pane over register.
		mats.glass.addBox(0, winY, faceZ+nz*0.039, winW, winH, 0.006)
	}

	// Side chrome louvers & mechanical reset crank on left (-X) side.
	leftX := -cabW * 0.5
	for i := 0; i < 4; i++ {
		ly := cabY0 + 0.22 + float64(i)*0.055
		mats.chrome.addBox(leftX-0.010, ly, 0, 0.018, 0.016, cabD*0.54)
	}
	// Reset crank shaft & angled handle.
	crankY := cabY0 + 1.04
	mats.chrome.addCylinder(mflpmVec3{leftX, crankY, 0}, mflpmVec3{leftX - 0.065, crankY, 0}, 0.018, 0.016, 12, true, true)
	mats.chrome.addBox(leftX-0.068, crankY-0.065, 0, 0.018, 0.14, 0.022)
	mats.rubber.addCylinder(mflpmVec3{leftX - 0.068, crankY - 0.125, 0}, mflpmVec3{leftX - 0.13, crankY - 0.125, 0}, 0.016, 0.018, 12, true, true)

	// Domed upper hood cap & stepped chrome globe collar.
	hoodY := cabY0 + cabH
	mats.body.addEllipsoid(mflpmVec3{0, hoodY, 0}, cabW*0.49, 0.10, cabD*0.48, 20, 10)
	collarBot := hoodY + 0.08
	collarTop := collarBot + 0.095
	mats.chrome.addCylinder(mflpmVec3{0, collarBot, 0}, mflpmVec3{0, collarTop, 0}, 0.125, 0.105, mflpmCylSegs, true, true)

	// Iconic illuminated 1950s circular glass marquee crown globe.
	globeR := 0.21
	globeCY := collarTop + globeR*0.92
	// Flattened circular lens body (classic milk-glass gas globe profile).
	mats.marquee.addEllipsoid(mflpmVec3{0, globeCY, 0}, globeR, globeR, globeR*0.46, mflpmGlobeSegs, 14)
	// Outer chrome retaining ring around globe circumference.
	mats.chrome.addTorusZ(mflpmVec3{0, globeCY, 0}, globeR*0.98, 0.022, mflpmGlobeSegs, 10)
	// Decorative chrome finial spike on top of globe ring.
	mats.chrome.addCylinder(mflpmVec3{0, globeCY + globeR + 0.01, 0}, mflpmVec3{0, globeCY + globeR + 0.065, 0}, 0.020, 0.005, 12, true, true)

	// Right-side (+X) hose swivel elbow, holstered nozzle, and sweeping curved rubber hose.
	rightX := cabW * 0.5
	hoseOut := mflpmVec3{rightX + 0.055, cabY0 + 1.24, -0.05}
	mats.chrome.addCylinder(mflpmVec3{rightX - 0.01, hoseOut.y, hoseOut.z}, hoseOut, 0.028, 0.024, 12, true, true)
	mats.chrome.addEllipsoid(hoseOut, 0.030, 0.030, 0.030, 12, 8)

	nozzleAnchor := mflpmVec3{rightX + 0.015, cabY0 + 0.96, 0.06}
	nozzleSwivel := mflpmBuildFuelNozzle(mats, nozzleAnchor, 1.0)

	sag := 0.56 + rng.rangeF(-0.04, 0.05)
	outBow := 0.17 + rng.rangeF(-0.02, 0.025)
	mflpmAddHoseArc(mats, hoseOut, nozzleSwivel, 1.0, sag, outBow, 0.018, 22)

	// Side sight-glass flow gauge ("Visigauge") above hose outlet.
	mats.chrome.addCylinder(mflpmVec3{rightX, cabY0 + 1.35, 0.06}, mflpmVec3{rightX + 0.055, cabY0 + 1.35, 0.06}, 0.030, 0.026, 14, true, true)
	mats.glass.addEllipsoid(mflpmVec3{rightX + 0.055, cabY0 + 1.35, 0.06}, 0.024, 0.024, 0.024, 12, 8)
}

// Style 2: Modern Multi-Grade Digital Gas Station Dispenser.

func mflpmBuildModern(mats *mflpmMaterials, opts mflpmOptions, rng *mflpmRNG) {
	baseY := 0.0
	if opts.base {
		curbH := 0.16
		mflpmBuildIslandCurb(mats, 1.98, 0.96, curbH, 0.78, opts.style, rng)
		baseY = curbH + curbH*0.22
	}

	// Lower hydraulic cabinet housing.
	lowW, lowH, lowD := 1.04, 0.86, 0.58
	mats.darkMetal.addBox(0, baseY+0.04, 0, lowW+0.04, 0.08, lowD+0.04)
	cabY0 := baseY + 0.08
	mats.body.addChamferBox(0, cabY0+lowH*0.5, 0, lowW, lowH, lowD, 0.03)

	// Access service door panel seams & ventilation louvers on lower cabinet.
	for _, nz := range []float64{1.0, -1.0} {
		fz := nz * lowD * 0.5
		mats.accent.addBox(0, cabY0+lowH*0.5, fz+nz*0.008, lowW*0.84, lowH*0.76, 0.016)
		for i := 0; i < 4; i++ {
			ly := cabY0 + 0.14 + float64(i)*0.038
			mats.darkMetal.addBox(0, ly, fz+nz*0.018, lowW*0.48, 0.012, 0.010)
		}
		// Recessed chrome lock cylinder.
		mats.chrome.addCylinder(mflpmVec3{lowW * 0.34, cabY0 + lowH*0.78, fz}, mflpmVec3{lowW * 0.34, cabY0 + lowH*0.78, fz + nz*0.024}, 0.014, 0.014, 12, false, true)
	}

	// Twin side structural columns rising to overhead valence arch.
	colY0 := cabY0 + lowH
	colH := 1.18
	colW := 0.16
	colD := 0.52
	for _, side := range []float64{-1.0, 1.0} {
		cx := side * (lowW*0.5 - colW*0.5)
		mats.body.addChamferBox(cx, colY0+colH*0.5, 0, colW, colH, colD, 0.024)
		// Vertical accent stripe on outer column edge.
		mats.accent.addBox(cx+side*(colW*0.5+0.006), colY0+colH*0.5, 0, 0.012, colH*0.92, colD*0.55)
	}

	// Central electronics & display console head mounted between columns.
	headW := lowW - colW*2.0 - 0.02
	headH := 0.78
	headD := 0.44
	headCY := colY0 + 0.46
	mats.darkMetal.addBox(0, headCY, 0, headW, headH, headD)

	// Front and back user interfaces (digital price/volume display, grade buttons, card reader).
	for _, nz := range []float64{1.0, -1.0} {
		fz := nz * headD * 0.5
		// Main backlit multi-line LCD price & gallon readout display.
		dispY := headCY + 0.19
		dispW, dispH := headW*0.84, 0.24
		mats.chrome.addBox(0, dispY, fz+nz*0.008, dispW+0.024, dispH+0.024, 0.016)
		mats.display.addBox(0, dispY, fz+nz*0.017, dispW, dispH, 0.008)
		// Subtle horizontal digital readout divider bar.
		mats.darkMetal.addBox(0, dispY-0.01, fz+nz*0.022, dispW*0.94, 0.010, 0.004)
		// Protective anti-glare glass pane.
		mats.glass.addBox(0, dispY, fz+nz*0.025, dispW+0.008, dispH+0.008, 0.004)

		// Three octane grade selector buttons (87 / 89 / 93) below display.
		mflpmBuildGradeButtons(mats, -nz*0.11, headCY-0.04, fz, nz, headW*0.50, rng)

		// Card reader, PIN keypad, and receipt printer beside grade buttons.
		mflpmBuildCardReader(mats, nz*0.21, headCY-0.08, fz, nz)

		// Small speaker grille & intercom call button at lower left.
		mats.chrome.addBox(-nz*0.22, headCY-0.23, fz+nz*0.010, 0.12, 0.055, 0.010)
		mats.indicator.addBox(-nz*0.06, headCY-0.23, fz+nz*0.014, 0.036, 0.036, 0.012)
	}

	// Overhead canopy valance arch with illuminated price/brand marquee header.
	valY0 := colY0 + colH
	valH := 0.30
	valW := lowW + 0.16
	valD := lowD + 0.08
	mats.body.addChamferBox(0, valY0+valH*0.5-0.003, 0, valW, valH-0.006, valD, 0.035)
	// Accent trim band at top and bottom of valance.
	mats.accent.addBox(0, valY0+valH-0.022, 0, valW+0.02, 0.044, valD+0.02)
	mats.chrome.addBox(0, valY0+0.016, 0, valW+0.01, 0.024, valD+0.01)

	// Glowing front & back marquee header sign panels.
	for _, nz := range []float64{1.0, -1.0} {
		fz := nz * valD * 0.5
		mats.marquee.addBox(0, valY0+valH*0.5, fz+nz*0.008, valW*0.86, valH*0.64, 0.014)
	}

	// Dual high-hose overhead retractor elbows, curved rubber hoses, and holstered nozzles on both sides.
	for _, side := range []float64{-1.0, 1.0} {
		colOuterX := side * (lowW * 0.5)
		// Overhead high-hose outlet manifold under the valance.
		hoseStart := mflpmVec3{colOuterX + side*0.06, valY0 - 0.04, side * 0.04}
		mats.chrome.addCylinder(
			mflpmVec3{colOuterX - side*0.02, hoseStart.y + 0.04, hoseStart.z},
			hoseStart,
			0.026, 0.022, 12, true, true,
		)
		// Retractor coil spring cuff.
		mats.darkMetal.addCylinder(
			hoseStart,
			mflpmVec3{hoseStart.x + side*0.02, hoseStart.y - 0.08, hoseStart.z},
			0.024, 0.020, 12, true, true,
		)

		// Holstered nozzle mid-column.
		nozzleAnchor := mflpmVec3{colOuterX + side*0.015, colY0 + 0.34, side * 0.04}
		nozzleSwivel := mflpmBuildFuelNozzle(mats, nozzleAnchor, side)

		sag := 0.72 + rng.rangeF(-0.05, 0.06)
		outBow := 0.20 + rng.rangeF(-0.02, 0.03)
		mflpmAddHoseArc(mats, mflpmVec3{hoseStart.x + side*0.02, hoseStart.y - 0.08, hoseStart.z}, nozzleSwivel, side, sag, outBow, 0.017, 24)
	}
}

// Style 3: Sci-Fi EV / Hydrogen High-Power Fast-Charging Pedestal.

func mflpmBuildEV(mats *mflpmMaterials, opts mflpmOptions, rng *mflpmRNG) {
	baseY := 0.0
	if opts.base {
		curbH := 0.14
		mflpmBuildIslandCurb(mats, 1.72, 0.90, curbH, 0.68, opts.style, rng)
		baseY = curbH + curbH*0.22
	}

	// Stepped brushed-metal mounting plinth with recessed ambient under-glow trim.
	plinthH := 0.10
	mats.darkMetal.addChamferBox(0, baseY+plinthH*0.5, 0, 0.86, plinthH, 0.56, 0.08)
	mats.indicator.addChamferBox(0, baseY+plinthH+0.012, 0, 0.80, 0.022, 0.50, 0.075)

	// Main sculpted chamfered monolith tower body.
	towerY0 := baseY + plinthH + 0.022
	towerW := 0.76
	towerH := 1.96
	towerD := 0.44
	mats.body.addChamferBox(0, towerY0+towerH*0.5, 0, towerW, towerH, towerD, 0.10)

	// Sculpted side aero-fins & full-height vertical glowing status LED lightbars.
	for _, side := range []float64{-1.0, 1.0} {
		fx := side * (towerW*0.5 + 0.022)
		mats.darkMetal.addChamferBox(fx, towerY0+towerH*0.52, 0, 0.056, towerH*0.88, towerD*0.64, 0.018)
		// Glowing vertical charge-state lightbar embedded along front edge of each aero-fin.
		mats.marquee.addBox(fx+side*0.018, towerY0+towerH*0.54, towerD*0.26, 0.016, towerH*0.76, 0.022)
		mats.marquee.addBox(fx+side*0.018, towerY0+towerH*0.54, -towerD*0.26, 0.016, towerH*0.76, 0.022)
	}

	// Front & back angled touchscreen interfaces, SoC bar graphs, RFID tap pads, and cooling louvers.
	activeBars := 3 + int(rng.nextU64()%4) // 3..6 lit charge bars
	for _, nz := range []float64{1.0, -1.0} {
		fz := nz * towerD * 0.5
		// Large dark glass monolith screen bezel.
		screenY := towerY0 + 1.24
		screenW, screenH := 0.48, 0.54
		mats.darkMetal.addChamferBox(0, screenY, fz+nz*0.014, screenW+0.04, screenH+0.04, 0.028, 0.028)
		mats.display.addBox(0, screenY+0.03, fz+nz*0.028, screenW-0.02, screenH-0.10, 0.008)

		// Segmented state-of-charge (SoC) LED progress bars across lower display.
		for b := 0; b < 6; b++ {
			bx := -0.175 + float64(b)*0.070
			if b < activeBars {
				mats.indicator.addBox(bx, screenY-0.19, fz+nz*0.032, 0.050, 0.030, 0.008)
			} else {
				mats.darkMetal.addBox(bx, screenY-0.19, fz+nz*0.031, 0.050, 0.030, 0.006)
			}
		}
		// Flush protective glass screen cover.
		mats.glass.addBox(0, screenY, fz+nz*0.036, screenW+0.01, screenH+0.01, 0.005)

		// Contactless RFID / NFC payment pad & emergency stop button below screen.
		padY := towerY0 + 0.74
		mats.darkMetal.addChamferBox(0, padY, fz+nz*0.016, 0.36, 0.20, 0.028, 0.02)
		// Glowing RFID tap halo.
		mats.indicator.addBox(-nz*0.08, padY+0.02, fz+nz*0.032, 0.11, 0.085, 0.008)
		// Card slot + mini keypad on right half of pad.
		mats.chrome.addBox(nz*0.09, padY+0.04, fz+nz*0.032, 0.085, 0.024, 0.010)
		// Emergency stop mushroom button.
		mats.accent.addCylinder(
			mflpmVec3{nz * 0.09, padY - 0.045, fz + nz*0.026},
			mflpmVec3{nz * 0.09, padY - 0.045, fz + nz*0.052},
			0.026, 0.024, 14, true, true,
		)

		// Lower high-airflow liquid-cooling radiator intake louvers.
		for i := 0; i < 6; i++ {
			ly := towerY0 + 0.16 + float64(i)*0.052
			mats.darkMetal.addBox(0, ly, fz+nz*0.014, 0.44, 0.020, 0.022)
		}
	}

	// Cantilevered overhead status halo crown cap & marquee bezel.
	crownY := towerY0 + towerH
	mats.darkMetal.addChamferBox(0, crownY+0.06, 0, towerW+0.14, 0.12, towerD+0.18, 0.07)
	mats.marquee.addChamferBox(0, crownY+0.135, 0, towerW+0.08, 0.055, towerD+0.12, 0.06)
	mats.body.addChamferBox(0, crownY+0.19, 0, towerW+0.16, 0.065, towerD+0.20, 0.07)

	// Overhead spring-loaded cable management boom & liquid-cooled charging cable + holstered coupler on +X side.
	rightX := towerW * 0.5
	boomBase := mflpmVec3{rightX + 0.02, crownY + 0.02, 0}
	boomTip := mflpmVec3{rightX + 0.34, crownY + 0.14, 0}
	mats.chrome.addCylinder(boomBase, boomTip, 0.024, 0.018, 14, true, true)
	mats.darkMetal.addEllipsoid(boomTip, 0.034, 0.034, 0.034, 12, 8)

	// Holstered CCS/H2 coupler docked on right flank.
	couplerAnchor := mflpmVec3{rightX + 0.048, towerY0 + 1.08, 0.02}
	couplerTail := mflpmBuildEVCoupler(mats, couplerAnchor, 1.0)

	// Heavy liquid-cooled charging cable draped smoothly from overhead boom to coupler.
	sag := 0.66 + rng.rangeF(-0.04, 0.06)
	outBow := 0.24 + rng.rangeF(-0.02, 0.03)
	mflpmAddHoseArc(mats, mflpmVec3{boomTip.x, boomTip.y - 0.02, boomTip.z}, couplerTail, 1.0, sag, outBow, 0.022, 26)
}

// Material palette lookup per finish preset and lit state.

type mflpmPalette struct {
	bodyColor     math3d.Vec4
	bodyRough     float32
	bodyMetal     float32
	accentColor   math3d.Vec4
	accentRough   float32
	accentMetal   float32
	chromeColor   math3d.Vec4
	chromeRough   float32
	chromeMetal   float32
	darkColor     math3d.Vec4
	displayLit    math3d.Vec4
	displayEmit   math3d.Vec3
	marqueeLit    math3d.Vec4
	marqueeEmit   math3d.Vec3
	indicatorLit  math3d.Vec4
	indicatorEmit math3d.Vec3
}

func mflpmPaletteFor(preset, style string) mflpmPalette {
	switch preset {
	case mflpmMatIndustrial:
		return mflpmPalette{
			bodyColor:     math3d.Vec4{X: 0.22, Y: 0.26, Z: 0.31, W: 1.0},
			bodyRough:     0.42,
			bodyMetal:     0.35,
			accentColor:   math3d.Vec4{X: 0.92, Y: 0.68, Z: 0.08, W: 1.0},
			accentRough:   0.38,
			accentMetal:   0.12,
			chromeColor:   math3d.Vec4{X: 0.80, Y: 0.82, Z: 0.84, W: 1.0},
			chromeRough:   0.22,
			chromeMetal:   0.88,
			darkColor:     math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1.0},
			displayLit:    math3d.Vec4{X: 0.16, Y: 0.85, Z: 0.48, W: 1.0},
			displayEmit:   math3d.Vec3{X: 0.25, Y: 1.35, Z: 0.72},
			marqueeLit:    math3d.Vec4{X: 0.96, Y: 0.92, Z: 0.78, W: 1.0},
			marqueeEmit:   math3d.Vec3{X: 1.35, Y: 1.25, Z: 0.92},
			indicatorLit:  math3d.Vec4{X: 0.98, Y: 0.72, Z: 0.12, W: 1.0},
			indicatorEmit: math3d.Vec3{X: 1.40, Y: 0.95, Z: 0.18},
		}
	case mflpmMatCyber:
		return mflpmPalette{
			bodyColor:     math3d.Vec4{X: 0.13, Y: 0.15, Z: 0.19, W: 1.0},
			bodyRough:     0.28,
			bodyMetal:     0.48,
			accentColor:   math3d.Vec4{X: 0.85, Y: 0.20, Z: 0.24, W: 1.0},
			accentRough:   0.34,
			accentMetal:   0.22,
			chromeColor:   math3d.Vec4{X: 0.74, Y: 0.78, Z: 0.82, W: 1.0},
			chromeRough:   0.18,
			chromeMetal:   0.92,
			darkColor:     math3d.Vec4{X: 0.07, Y: 0.08, Z: 0.10, W: 1.0},
			displayLit:    math3d.Vec4{X: 0.12, Y: 0.78, Z: 0.96, W: 1.0},
			displayEmit:   math3d.Vec3{X: 0.20, Y: 1.28, Z: 1.65},
			marqueeLit:    math3d.Vec4{X: 0.15, Y: 0.90, Z: 0.95, W: 1.0},
			marqueeEmit:   math3d.Vec3{X: 0.25, Y: 1.45, Z: 1.60},
			indicatorLit:  math3d.Vec4{X: 0.18, Y: 0.95, Z: 0.56, W: 1.0},
			indicatorEmit: math3d.Vec3{X: 0.28, Y: 1.40, Z: 0.80},
		}
	case mflpmMatWeathered:
		return mflpmPalette{
			bodyColor:     math3d.Vec4{X: 0.28, Y: 0.44, Z: 0.42, W: 1.0},
			bodyRough:     0.74,
			bodyMetal:     0.18,
			accentColor:   math3d.Vec4{X: 0.58, Y: 0.30, Z: 0.18, W: 1.0},
			accentRough:   0.80,
			accentMetal:   0.22,
			chromeColor:   math3d.Vec4{X: 0.58, Y: 0.56, Z: 0.52, W: 1.0},
			chromeRough:   0.48,
			chromeMetal:   0.72,
			darkColor:     math3d.Vec4{X: 0.16, Y: 0.15, Z: 0.14, W: 1.0},
			displayLit:    math3d.Vec4{X: 0.88, Y: 0.68, Z: 0.34, W: 1.0},
			displayEmit:   math3d.Vec3{X: 1.05, Y: 0.75, Z: 0.32},
			marqueeLit:    math3d.Vec4{X: 0.92, Y: 0.80, Z: 0.54, W: 1.0},
			marqueeEmit:   math3d.Vec3{X: 1.15, Y: 0.92, Z: 0.52},
			indicatorLit:  math3d.Vec4{X: 0.92, Y: 0.48, Z: 0.16, W: 1.0},
			indicatorEmit: math3d.Vec3{X: 1.10, Y: 0.52, Z: 0.16},
		}
	case mflpmMatClean:
		return mflpmPalette{
			bodyColor:     math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.94, W: 1.0},
			bodyRough:     0.26,
			bodyMetal:     0.12,
			accentColor:   math3d.Vec4{X: 0.14, Y: 0.62, Z: 0.44, W: 1.0},
			accentRough:   0.32,
			accentMetal:   0.10,
			chromeColor:   math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.90, W: 1.0},
			chromeRough:   0.16,
			chromeMetal:   0.92,
			darkColor:     math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.18, W: 1.0},
			displayLit:    math3d.Vec4{X: 0.24, Y: 0.88, Z: 0.68, W: 1.0},
			displayEmit:   math3d.Vec3{X: 0.32, Y: 1.32, Z: 0.98},
			marqueeLit:    math3d.Vec4{X: 0.92, Y: 0.98, Z: 0.95, W: 1.0},
			marqueeEmit:   math3d.Vec3{X: 1.25, Y: 1.40, Z: 1.32},
			indicatorLit:  math3d.Vec4{X: 0.22, Y: 0.94, Z: 0.52, W: 1.0},
			indicatorEmit: math3d.Vec3{X: 0.30, Y: 1.35, Z: 0.72},
		}
	default: // mflpmMatEnamel (classic 1950s red & cream enamel + chrome)
		dispLit := math3d.Vec4{X: 0.96, Y: 0.90, Z: 0.74, W: 1.0}
		dispEmit := math3d.Vec3{X: 1.15, Y: 1.02, Z: 0.72}
		if style == mflpmStyleEV {
			dispLit = math3d.Vec4{X: 0.22, Y: 0.82, Z: 0.94, W: 1.0}
			dispEmit = math3d.Vec3{X: 0.30, Y: 1.20, Z: 1.45}
		}
		return mflpmPalette{
			bodyColor:     math3d.Vec4{X: 0.76, Y: 0.12, Z: 0.12, W: 1.0},
			bodyRough:     0.22,
			bodyMetal:     0.18,
			accentColor:   math3d.Vec4{X: 0.93, Y: 0.89, Z: 0.78, W: 1.0},
			accentRough:   0.26,
			accentMetal:   0.10,
			chromeColor:   math3d.Vec4{X: 0.88, Y: 0.89, Z: 0.91, W: 1.0},
			chromeRough:   0.12,
			chromeMetal:   0.95,
			darkColor:     math3d.Vec4{X: 0.12, Y: 0.12, Z: 0.13, W: 1.0},
			displayLit:    dispLit,
			displayEmit:   dispEmit,
			marqueeLit:    math3d.Vec4{X: 0.98, Y: 0.94, Z: 0.80, W: 1.0},
			marqueeEmit:   math3d.Vec3{X: 1.48, Y: 1.32, Z: 0.96},
			indicatorLit:  math3d.Vec4{X: 0.98, Y: 0.64, Z: 0.14, W: 1.0},
			indicatorEmit: math3d.Vec3{X: 1.35, Y: 0.82, Z: 0.20},
		}
	}
}

func mflpmBuild(opts mflpmOptions) (*scenemodel.Built, mflpmReport, error) {
	if opts.style == "" {
		opts.style = mflpmDefaultStyle
	}
	if opts.material == "" {
		opts.material = mflpmDefaultMaterialForStyle(opts.style)
	}

	rng := mflpmNewRNG(opts.seed)
	mats := mflpmNewMaterials()

	switch opts.style {
	case mflpmStyleRetro:
		mflpmBuildRetro(mats, opts, rng)
	case mflpmStyleModern:
		mflpmBuildModern(mats, opts, rng)
	case mflpmStyleEV:
		mflpmBuildEV(mats, opts, rng)
	default:
		return nil, mflpmReport{}, fmt.Errorf("gen mesh fuelpump: unsupported style %q", opts.style)
	}

	bMin, bMax, ok := mats.bounds()
	if !ok {
		return nil, mflpmReport{}, errors.New("gen mesh fuelpump: generated empty geometry")
	}

	// Ground assembly strictly at Y = 0.
	if math.Abs(bMin[1]) > 1e-9 {
		dy := -bMin[1]
		for _, s := range mats.all() {
			s.translateY(dy)
		}
		bMin, bMax, _ = mats.bounds()
	}

	// Apply optional explicit target dimensions.
	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]
	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.width > 0 && curW > 1e-6 {
		sx = opts.width / curW
	}
	if opts.height > 0 && curH > 1e-6 {
		sy = opts.height / curH
	}
	if opts.depth > 0 && curD > 1e-6 {
		sz = opts.depth / curD
	}
	if sx != 1.0 || sy != 1.0 || sz != 1.0 {
		for _, s := range mats.all() {
			s.scaleAxes(sx, sy, sz)
		}
		bMin, bMax, _ = mats.bounds()
		if math.Abs(bMin[1]) > 1e-9 {
			dy := -bMin[1]
			for _, s := range mats.all() {
				s.translateY(dy)
			}
			bMin, bMax, _ = mats.bounds()
		}
	}

	pal := mflpmPaletteFor(opts.material, opts.style)
	dispColor := math3d.Vec4{X: 0.08, Y: 0.10, Z: 0.11, W: 1.0}
	dispEmit := math3d.Vec3{}
	marqColor := math3d.Vec4{X: 0.82, Y: 0.80, Z: 0.76, W: 1.0}
	marqEmit := math3d.Vec3{}
	indColor := math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.28, W: 1.0}
	indEmit := math3d.Vec3{}
	if opts.lit {
		dispColor = pal.displayLit
		dispEmit = pal.displayEmit
		marqColor = pal.marqueeLit
		marqEmit = pal.marqueeEmit
		indColor = pal.indicatorLit
		indEmit = pal.indicatorEmit
	}

	matDefs := []struct {
		sub *mflpmSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.body,
			mat: scenemodel.Material{
				Name:      "fuelpump_body",
				BaseColor: pal.bodyColor,
				Roughness: pal.bodyRough,
				Metallic:  pal.bodyMetal,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "fuelpump_accent",
				BaseColor: pal.accentColor,
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "fuelpump_chrome",
				BaseColor: pal.chromeColor,
				Roughness: pal.chromeRough,
				Metallic:  pal.chromeMetal,
			},
		},
		{
			sub: mats.darkMetal,
			mat: scenemodel.Material{
				Name:      "fuelpump_dark_metal",
				BaseColor: pal.darkColor,
				Roughness: 0.46,
				Metallic:  0.65,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "fuelpump_rubber",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.concrete,
			mat: scenemodel.Material{
				Name:      "fuelpump_concrete",
				BaseColor: math3d.Vec4{X: 0.56, Y: 0.55, Z: 0.52, W: 1.0},
				Roughness: 0.90,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:      "fuelpump_glass",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.82, Z: 0.86, W: 0.38},
				Roughness: 0.06,
				Metallic:  0.12,
			},
		},
		{
			sub: mats.display,
			mat: scenemodel.Material{
				Name:      "fuelpump_display",
				BaseColor: dispColor,
				Emissive:  dispEmit,
				Roughness: 0.14,
				Metallic:  0.06,
			},
		},
		{
			sub: mats.marquee,
			mat: scenemodel.Material{
				Name:      "fuelpump_marquee",
				BaseColor: marqColor,
				Emissive:  marqEmit,
				Roughness: 0.18,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.indicator,
			mat: scenemodel.Material{
				Name:      "fuelpump_indicator",
				BaseColor: indColor,
				Emissive:  indEmit,
				Roughness: 0.22,
				Metallic:  0.06,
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
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(def.sub.indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("fuelpump")
	if err := root.AddChild(node); err != nil {
		return nil, mflpmReport{}, fmt.Errorf("gen mesh fuelpump: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"fuelpump": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "fuelpump",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	cMin := mflpmCleanVec3(bMin)
	cMax := mflpmCleanVec3(bMax)
	rep := mflpmReport{
		Style:     opts.style,
		Material:  opts.material,
		Width:     mflpmRound5(cMax[0] - cMin[0]),
		Depth:     mflpmRound5(cMax[2] - cMin[2]),
		Height:    mflpmRound5(cMax[1] - cMin[1]),
		Lit:       opts.lit,
		Base:      opts.base,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: cMin,
		BoundsMax: cMax,
	}
	return built, rep, nil
}

func mflpmRound5(v float64) float64 {
	r := math.Round(v*1e5) / 1e5
	if r == 0 {
		return 0
	}
	return r
}

func mflpmCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mflpmRound5(v[0]), mflpmRound5(v[1]), mflpmRound5(v[2])}
}

func mflpmWriteGLB(outPath string, opts mflpmOptions) (mflpmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mflpmReport{}, errors.New("gen mesh fuelpump: output path is required")
	}

	built, rep, err := mflpmBuild(opts)
	if err != nil {
		return mflpmReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mflpmReport{}, fmt.Errorf("gen mesh fuelpump: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mflpmReport{}, fmt.Errorf("gen mesh fuelpump: mkdir: %w", err)
	}
	if err := mflpmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mflpmReport{}, fmt.Errorf("gen mesh fuelpump: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mflpmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshfuelpump-*.tmp")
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
