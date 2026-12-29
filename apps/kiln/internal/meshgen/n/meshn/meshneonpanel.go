package meshn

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
	mnnpDefaultStyle = "vertical"
	mnnpDefaultSeed  = int64(1)
)

var MeshneonpanelCommand = &clikit.Command{
	Name:    "meshneonpanel",
	Summary: "Generate procedural cyberpunk vertical kanji-style neon signboards, rooftop neon arrow marquees, and alleyway tube-neon light wall GLBs",
	Define:  mnnpDefine,
}

type mnnpOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Seed   int64
}

type mnnpReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mnnpResult struct {
	clikit.Result
	mnnpReport
}

func mnnpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mnnpDefaultStyle, "neon panel `style`: vertical, marquee, or wall")
	fs.Float64Var(&width, "width", 0, "panel `width` in meters (0 uses style default: 0.90 vertical, 3.20 marquee, 4.40 wall)")
	fs.Float64Var(&depth, "depth", 0, "panel housing `depth` in meters (0 uses style default: 0.34 vertical, 0.42 marquee, 0.48 wall)")
	fs.Float64Var(&height, "height", 0, "panel `height` in meters (0 uses style default: 3.40 vertical, 1.35 marquee, 2.80 wall)")
	fs.Int64Var(&seed, "seed", mnnpDefaultSeed, "deterministic PRNG `seed` for glyph layout, tube accents, and cabling variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh neonpanel takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh neonpanel needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "vertical", "marquee", "wall":
		default:
			return clikit.Usagef("-style must be vertical, marquee, or wall, got %q", style)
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

		opts := mnnpOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		rep, err := mnnpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mnnpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshneonpanel"},
			mnnpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mnnpRNG is a deterministic splitmix64 PRNG.
type mnnpRNG struct {
	state uint64
}

func mnnpNewRNG(seed int64) *mnnpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mnnpRNG{state: s}
}

func (r *mnnpRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mnnpRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mnnpRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mnnpRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// mnnpVec3 is a double-precision 3D vector for geometry construction.
type mnnpVec3 struct {
	x, y, z float64
}

func mnnpAdd3(a, b mnnpVec3) mnnpVec3 {
	return mnnpVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mnnpSub3(a, b mnnpVec3) mnnpVec3 {
	return mnnpVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mnnpScale3(a mnnpVec3, s float64) mnnpVec3 {
	return mnnpVec3{a.x * s, a.y * s, a.z * s}
}

func mnnpCross3(a, b mnnpVec3) mnnpVec3 {
	return mnnpVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mnnpLen3(v mnnpVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mnnpNorm3(v mnnpVec3) mnnpVec3 {
	l := mnnpLen3(v)
	if l < 1e-12 {
		return mnnpVec3{0, 1, 0}
	}
	inv := 1.0 / l
	return mnnpVec3{v.x * inv, v.y * inv, v.z * inv}
}

func mnnpOrthoBasis(dir mnnpVec3) (mnnpVec3, mnnpVec3) {
	d := mnnpNorm3(dir)
	ref := mnnpVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = mnnpVec3{1, 0, 0}
	}
	u := mnnpNorm3(mnnpCross3(ref, d))
	v := mnnpNorm3(mnnpCross3(d, u))
	return u, v
}

// mnnpSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mnnpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mnnpSubmesh) addVertex(p, n mnnpVec3, u, v float64) uint32 {
	n = mnnpNorm3(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mnnpSubmesh) addTri(a, b, c uint32) {
	if a == b || b == c || a == c {
		return
	}
	m.indices = append(m.indices, a, b, c)
}

func (m *mnnpSubmesh) addQuad(p0, p1, p2, p3 mnnpVec3) {
	e1 := mnnpSub3(p1, p0)
	e2 := mnnpSub3(p3, p0)
	n := mnnpNorm3(mnnpCross3(e1, e2))
	uLen := mnnpLen3(e1)
	vLen := mnnpLen3(e2)
	if uLen < 1e-9 || vLen < 1e-9 {
		return
	}
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, uLen, 0)
	i2 := m.addVertex(p2, n, uLen, vLen)
	i3 := m.addVertex(p3, n, 0, vLen)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mnnpSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mnnpVec3{x0, y0, z1}, mnnpVec3{x1, y0, z1}, mnnpVec3{x1, y1, z1}, mnnpVec3{x0, y1, z1})
	// -Z back
	m.addQuad(mnnpVec3{x1, y0, z0}, mnnpVec3{x0, y0, z0}, mnnpVec3{x0, y1, z0}, mnnpVec3{x1, y1, z0})
	// +X right
	m.addQuad(mnnpVec3{x1, y0, z1}, mnnpVec3{x1, y0, z0}, mnnpVec3{x1, y1, z0}, mnnpVec3{x1, y1, z1})
	// -X left
	m.addQuad(mnnpVec3{x0, y0, z0}, mnnpVec3{x0, y0, z1}, mnnpVec3{x0, y1, z1}, mnnpVec3{x0, y1, z0})
	// +Y top
	m.addQuad(mnnpVec3{x0, y1, z1}, mnnpVec3{x1, y1, z1}, mnnpVec3{x1, y1, z0}, mnnpVec3{x0, y1, z0})
	// -Y bottom
	m.addQuad(mnnpVec3{x0, y0, z0}, mnnpVec3{x1, y0, z0}, mnnpVec3{x1, y0, z1}, mnnpVec3{x0, y0, z1})
}

func (m *mnnpSubmesh) addOrientedBox(p0, p1 mnnpVec3, width, thickness float64) {
	delta := mnnpSub3(p1, p0)
	length := mnnpLen3(delta)
	if length < 1e-6 || width <= 1e-6 || thickness <= 1e-6 {
		return
	}
	u, v := mnnpOrthoBasis(delta)
	hw := mnnpScale3(u, width*0.5)
	ht := mnnpScale3(v, thickness*0.5)

	c00 := mnnpSub3(mnnpSub3(p0, hw), ht)
	c10 := mnnpSub3(mnnpAdd3(p0, hw), ht)
	c11 := mnnpAdd3(mnnpAdd3(p0, hw), ht)
	c01 := mnnpAdd3(mnnpSub3(p0, hw), ht)

	d00 := mnnpSub3(mnnpSub3(p1, hw), ht)
	d10 := mnnpSub3(mnnpAdd3(p1, hw), ht)
	d11 := mnnpAdd3(mnnpAdd3(p1, hw), ht)
	d01 := mnnpAdd3(mnnpSub3(p1, hw), ht)

	// Four side faces (outward normals)
	m.addQuad(c00, c10, d10, d00)
	m.addQuad(c10, c11, d11, d10)
	m.addQuad(c11, c01, d01, d11)
	m.addQuad(c01, c00, d00, d01)
	// End caps
	m.addQuad(c01, c11, c10, c00)
	m.addQuad(d00, d10, d11, d01)
}

func (m *mnnpSubmesh) addCylinder(p0, p1 mnnpVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	delta := mnnpSub3(p1, p0)
	length := mnnpLen3(delta)
	if length < 1e-6 || segs < 3 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	axis := mnnpScale3(delta, 1.0/length)
	u, v := mnnpOrthoBasis(axis)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	slope := (r0 - r1) / length

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mnnpAdd3(mnnpScale3(u, ca), mnnpScale3(v, sa))
		n := mnnpNorm3(mnnpAdd3(radial, mnnpScale3(axis, slope)))

		q0 := mnnpAdd3(p0, mnnpScale3(radial, r0))
		q1 := mnnpAdd3(p1, mnnpScale3(radial, r1))
		ring0[i] = m.addVertex(q0, n, t, 0)
		ring1[i] = m.addVertex(q1, n, t, length)
	}

	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mnnpScale3(axis, -1)
		center := m.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mnnpAdd3(mnnpScale3(u, ca), mnnpScale3(v, sa))
			q := mnnpAdd3(p0, mnnpScale3(radial, r0))
			capVerts[i] = m.addVertex(q, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(center, capVerts[next], capVerts[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := axis
		center := m.addVertex(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mnnpAdd3(mnnpScale3(u, ca), mnnpScale3(v, sa))
			q := mnnpAdd3(p1, mnnpScale3(radial, r1))
			capVerts[i] = m.addVertex(q, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(center, capVerts[i], capVerts[next])
		}
	}
}

func (m *mnnpSubmesh) addSphere(center mnnpVec3, radius float64, slices, stacks int) {
	if radius <= 1e-6 || slices < 4 || stacks < 3 {
		return
	}
	rings := make([][]uint32, stacks+1)
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		ring := make([]uint32, slices+1)
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := u * 2.0 * math.Pi
			n := mnnpVec3{
				x: sinP * math.Cos(theta),
				y: cosP,
				z: sinP * math.Sin(theta),
			}
			p := mnnpAdd3(center, mnnpScale3(n, radius))
			ring[sl] = m.addVertex(p, n, u, v)
		}
		rings[st] = ring
	}
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			a := rings[st][sl]
			b := rings[st+1][sl]
			c := rings[st+1][sl+1]
			d := rings[st][sl+1]
			if st != 0 {
				m.addTri(a, d, b)
			}
			if st != stacks-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

func (m *mnnpSubmesh) addTubePath(pts []mnnpVec3, radius float64, segs int) {
	if len(pts) < 2 || radius <= 1e-6 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		m.addCylinder(pts[i], pts[i+1], radius, radius, segs, i == 0, i == len(pts)-2)
	}
	for i := 1; i < len(pts)-1; i++ {
		m.addSphere(pts[i], radius*1.04, segs, 6)
	}
}

func (m *mnnpSubmesh) addRectFrame(cx, cy, cz, w, h, border, depth float64) {
	if border <= 1e-6 || w <= border*2 || h <= border*2 {
		m.addBox(cx, cy, cz, w, h, depth)
		return
	}
	// Top and bottom bars
	m.addBox(cx, cy+h*0.5-border*0.5, cz, w, border, depth)
	m.addBox(cx, cy-h*0.5+border*0.5, cz, w, border, depth)
	// Left and right vertical bars
	innerH := h - border*2
	m.addBox(cx-w*0.5+border*0.5, cy, cz, border, innerH, depth)
	m.addBox(cx+w*0.5-border*0.5, cy, cz, border, innerH, depth)
}

func (m *mnnpSubmesh) addCatenaryCable(p0, p1 mnnpVec3, sag, radius float64, steps int) {
	if steps < 3 {
		steps = 3
	}
	pts := make([]mnnpVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		p := mnnpVec3{
			x: p0.x + (p1.x-p0.x)*t,
			y: p0.y + (p1.y-p0.y)*t - 4.0*sag*t*(1.0-t),
			z: p0.z + (p1.z-p0.z)*t,
		}
		pts[i] = p
	}
	m.addTubePath(pts, radius, 6)
}

// mnnpMats holds the distinct PBR submeshes for a neon sign panel.
type mnnpMats struct {
	steel    *mnnpSubmesh
	rust     *mnnpSubmesh
	aluminum *mnnpSubmesh
	rubber   *mnnpSubmesh
	magenta  *mnnpSubmesh
	cyan     *mnnpSubmesh
	amber    *mnnpSubmesh
	lime     *mnnpSubmesh

	// pins holds the standoffs already placed, each by its foot and its head, so strokes that meet at a corner share one.
	pins map[[2]mnnpVec3]bool
}

func mnnpNewMats() *mnnpMats {
	return &mnnpMats{
		pins:     map[[2]mnnpVec3]bool{},
		steel:    &mnnpSubmesh{},
		rust:     &mnnpSubmesh{},
		aluminum: &mnnpSubmesh{},
		rubber:   &mnnpSubmesh{},
		magenta:  &mnnpSubmesh{},
		cyan:     &mnnpSubmesh{},
		amber:    &mnnpSubmesh{},
		lime:     &mnnpSubmesh{},
	}
}

func (ms *mnnpMats) all() []*mnnpSubmesh {
	return []*mnnpSubmesh{
		ms.steel, ms.rust, ms.aluminum, ms.rubber,
		ms.magenta, ms.cyan, ms.amber, ms.lime,
	}
}

func (ms *mnnpMats) neonByIndex(idx int) *mnnpSubmesh {
	switch ((idx % 4) + 4) % 4 {
	case 0:
		return ms.magenta
	case 1:
		return ms.cyan
	case 2:
		return ms.amber
	default:
		return ms.lime
	}
}

// mnnpAddNeonStroke adds a glowing neon stroke segment on a sign face with rubber electrode boots and aluminum standoffs.
func mnnpAddNeonStroke(ms *mnnpMats, tube *mnnpSubmesh, p0, p1 mnnpVec3, faceZ, tubeR float64) {
	tube.addCylinder(p0, p1, tubeR, tubeR, 8, true, true)
	// Electrode rubber caps at both ends
	dir := mnnpNorm3(mnnpSub3(p1, p0))
	bootLen := tubeR * 1.4
	ms.rubber.addCylinder(p0, mnnpAdd3(p0, mnnpScale3(dir, bootLen)), tubeR*1.28, tubeR*1.28, 6, true, true)
	ms.rubber.addCylinder(mnnpSub3(p1, mnnpScale3(dir, bootLen)), p1, tubeR*1.28, tubeR*1.28, 6, true, true)
	// Standoff pins into the backing face
	for _, head := range [2]mnnpVec3{p0, p1} {
		foot := mnnpVec3{head.x, head.y, faceZ}
		if !ms.pins[[2]mnnpVec3{foot, head}] {
			ms.pins[[2]mnnpVec3{foot, head}] = true
			ms.aluminum.addCylinder(foot, head, tubeR*0.42, tubeR*0.42, 6, false, false)
		}
	}
}

// mnnpAddKanjiGlyph builds a procedural kanji-inspired geometric neon character in a cell centered at (cx, cy).
func mnnpAddKanjiGlyph(ms *mnnpMats, tube *mnnpSubmesh, cx, cy, cellW, cellH, faceZ, zOff, tubeR float64, variant int) {
	z := faceZ + zOff
	hw := cellW * 0.42
	hh := cellH * 0.42

	stroke := func(x0, y0, x1, y1 float64) {
		p0 := mnnpVec3{cx + x0*hw, cy + y0*hh, z}
		p1 := mnnpVec3{cx + x1*hw, cy + y1*hh, z}
		mnnpAddNeonStroke(ms, tube, p0, p1, faceZ, tubeR)
	}

	switch ((variant % 6) + 6) % 6 {
	case 0:
		// Gate / "Electric" inspired glyph: top bar, center vertical, boxed middle, bottom ticks
		stroke(-0.95, 0.85, 0.95, 0.85)
		stroke(0.0, 0.95, 0.0, -0.95)
		stroke(-0.75, 0.30, 0.75, 0.30)
		stroke(-0.75, -0.25, 0.75, -0.25)
		stroke(-0.75, 0.30, -0.75, -0.25)
		stroke(0.75, 0.30, 0.75, -0.25)
		stroke(-0.55, -0.82, 0.85, -0.82)
	case 1:
		// "Night / Cyber" inspired glyph: roof dot, top bar, left radical, right diagonal cross
		stroke(0.0, 0.95, 0.0, 0.65)
		stroke(-0.92, 0.62, 0.92, 0.62)
		stroke(-0.68, 0.38, -0.68, -0.88)
		stroke(-0.92, -0.10, -0.30, 0.15)
		stroke(0.10, 0.32, 0.82, 0.32)
		stroke(0.75, 0.32, -0.12, -0.85)
		stroke(0.05, 0.05, 0.88, -0.85)
	case 2:
		// "Power / Neo" inspired glyph: outer frame + inner cross + bottom foot
		stroke(-0.82, 0.82, 0.82, 0.82)
		stroke(-0.82, 0.82, -0.82, -0.45)
		stroke(0.82, 0.82, 0.82, -0.45)
		stroke(-0.82, 0.18, 0.82, 0.18)
		stroke(0.0, 0.82, 0.0, -0.88)
		stroke(-0.95, -0.88, 0.95, -0.88)
	case 3:
		// "Blade / Dragon" inspired glyph: double horizontals, swept legs, hook
		stroke(-0.85, 0.82, 0.85, 0.82)
		stroke(-0.65, 0.25, 0.65, 0.25)
		stroke(-0.15, 0.82, -0.78, -0.85)
		stroke(0.25, 0.82, 0.25, -0.78)
		stroke(0.25, -0.78, 0.88, -0.78)
		stroke(0.88, -0.78, 0.88, -0.38)
	case 4:
		// "Tower / Signal" inspired glyph: three-tier pagoda bars + vertical spine
		stroke(-0.55, 0.86, 0.55, 0.86)
		stroke(-0.88, 0.28, 0.88, 0.28)
		stroke(-0.62, -0.28, 0.62, -0.28)
		stroke(-0.95, -0.86, 0.95, -0.86)
		stroke(0.0, 0.86, 0.0, -0.86)
	default:
		// "Star / Bar" inspired glyph: split upper box + lower spread legs
		stroke(-0.78, 0.84, 0.78, 0.84)
		stroke(-0.78, 0.84, -0.78, 0.12)
		stroke(0.78, 0.84, 0.78, 0.12)
		stroke(-0.78, 0.12, 0.78, 0.12)
		stroke(-0.92, -0.28, 0.92, -0.28)
		stroke(-0.28, -0.28, -0.82, -0.88)
		stroke(0.28, -0.28, 0.82, -0.88)
	}
}

// mnnpBuildVertical builds a tall cantilevered Japanese/cyberpunk alley hanging neon lightbox.
func mnnpBuildVertical(ms *mnnpMats, rng *mnnpRNG, w, d, h float64) {
	// Keep the sign body centered in X with mounting brackets extending to -X.
	boxCY := h * 0.5
	bezel := math.Max(0.04, math.Min(w, h)*0.075)
	faceInset := math.Min(d*0.18, 0.05)
	coreD := math.Max(d-faceInset*2, d*0.55)

	// Main sheet-metal recessed housing core
	ms.steel.addBox(0, boxCY, 0, w-bezel*0.6, h-bezel*0.6, coreD)
	// Front & back raised steel bezels
	ms.steel.addRectFrame(0, boxCY, d*0.5-faceInset*0.5, w, h, bezel, faceInset)
	ms.steel.addRectFrame(0, boxCY, -d*0.5+faceInset*0.5, w, h, bezel, faceInset)

	// Top rain hood canopy and bottom drip lip
	hoodD := d + 0.10
	ms.steel.addBox(0, h+0.025, 0, w+0.08, 0.05, hoodD)
	ms.rust.addBox(0, h+0.055, 0, w+0.04, 0.02, hoodD-0.04)
	ms.rust.addBox(0, 0.015, 0, w+0.04, 0.03, d+0.04)

	// Corner reinforcement gusset plates with bolts on all 4 corners (front & back)
	gussetW := bezel * 1.45
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			gx := sx * (w*0.5 - gussetW*0.35)
			gy := boxCY + sy*(h*0.5-gussetW*0.35)
			ms.rust.addBox(gx, gy, d*0.5+0.008, gussetW, gussetW, 0.016)
			ms.rust.addBox(gx, gy, -d*0.5-0.008, gussetW, gussetW, 0.016)
			ms.aluminum.addSphere(mnnpVec3{gx, gy, d*0.5 + 0.018}, 0.011, 6, 4)
			ms.aluminum.addSphere(mnnpVec3{gx, gy, -d*0.5 - 0.018}, 0.011, 6, 4)
		}
	}

	// Cantilevered wall-mounting brackets on -X side
	bracketSpan := math.Max(0.32, w*0.42)
	wallX := -w*0.5 - bracketSpan
	mountYs := []float64{h * 0.22, h * 0.78}
	for _, my := range mountYs {
		// Wall anchor plate
		ms.rust.addBox(wallX, my, 0, 0.035, 0.34, math.Max(d*0.85, 0.24))
		// Corner anchor bolts on wall plate
		for _, bz := range []float64{-0.08, 0.08} {
			for _, by := range []float64{-0.11, 0.11} {
				ms.aluminum.addCylinder(
					mnnpVec3{wallX - 0.025, my + by, bz},
					mnnpVec3{wallX + 0.025, my + by, bz},
					0.012, 0.012, 6, true, true,
				)
			}
		}
		// Upper & lower horizontal cantilever arms
		ms.steel.addBox(wallX+bracketSpan*0.5, my+0.06, 0, bracketSpan, 0.048, 0.065)
		ms.steel.addBox(wallX+bracketSpan*0.5, my-0.06, 0, bracketSpan, 0.048, 0.065)
		// Diagonal gusset brace
		ms.steel.addOrientedBox(
			mnnpVec3{wallX + 0.02, my - 0.20, 0},
			mnnpVec3{-w*0.5 - 0.02, my + 0.05, 0},
			0.038, 0.042,
		)
		// Mounting clamp collar on sign edge
		ms.rust.addBox(-w*0.5-0.01, my, 0, 0.04, 0.22, d*0.92)
	}

	// Exposed transformer box on the mounting side with cooling fins
	txX := wallX + bracketSpan*0.42
	txY := h * 0.50
	txW, txH, txD := math.Min(bracketSpan*0.52, 0.22), 0.36, math.Min(d*0.82, 0.24)
	ms.steel.addBox(txX, txY, 0, txW, txH, txD)
	for i := -2; i <= 2; i++ {
		finY := txY + float64(i)*0.055
		ms.aluminum.addBox(txX, finY, txD*0.5+0.012, txW*0.82, 0.014, 0.024)
		ms.aluminum.addBox(txX, finY, -txD*0.5-0.012, txW*0.82, 0.014, 0.024)
	}
	// Green/lime status pilot LED on transformer
	ms.lime.addSphere(mnnpVec3{txX, txY + txH*0.32, txD*0.5 + 0.014}, 0.015, 8, 6)

	// Brushed aluminum conduit pipes from transformer to top and bottom of housing
	conduitR := 0.016
	ms.aluminum.addTubePath([]mnnpVec3{
		{txX, txY + txH*0.5, 0.03},
		{txX, h * 0.90, 0.03},
		{-w*0.5 + 0.02, h * 0.90, 0.03},
	}, conduitR, 8)
	ms.aluminum.addTubePath([]mnnpVec3{
		{txX, txY - txH*0.5, -0.03},
		{txX, h * 0.12, -0.03},
		{-w*0.5 + 0.02, h * 0.12, -0.03},
	}, conduitR, 8)

	// Draped dark rubber power cables with seed-varied sag
	sag1 := rng.rangeF(0.08, 0.16)
	sag2 := rng.rangeF(0.06, 0.14)
	ms.rubber.addCatenaryCable(
		mnnpVec3{wallX + 0.02, h * 0.72, 0.05},
		mnnpVec3{txX, txY + txH*0.42, 0.05},
		sag1, 0.012, 8,
	)
	ms.rubber.addCatenaryCable(
		mnnpVec3{wallX + 0.02, h * 0.28, -0.05},
		mnnpVec3{txX, txY - txH*0.42, -0.05},
		sag2, 0.012, 8,
	)

	// Perimeter neon raceway tubes on both front (+Z) and back (-Z) faces
	tubeR := math.Max(0.014, math.Min(w, h)*0.020)
	primaryNeon := ms.neonByIndex(rng.intn(2))    // magenta or cyan
	accentNeon := ms.neonByIndex(rng.intn(2) + 2) // amber or lime
	glyphNeon := ms.cyan
	if primaryNeon == ms.cyan {
		glyphNeon = ms.magenta
	}

	innerW := w - bezel*2.4
	innerH := h - bezel*2.4
	for _, zSign := range []float64{1, -1} {
		faceZ := zSign * coreD * 0.5
		tubeZ := faceZ + zSign*(faceInset*0.65+tubeR*1.2)
		px := innerW * 0.5
		py0 := boxCY - innerH*0.5
		py1 := boxCY + innerH*0.5

		// Perimeter neon loop
		perim := []mnnpVec3{
			{-px, py0, tubeZ},
			{px, py0, tubeZ},
			{px, py1, tubeZ},
			{-px, py1, tubeZ},
			{-px, py0, tubeZ},
		}
		primaryNeon.addTubePath(perim, tubeR, 8)

		// Perimeter standoffs
		for _, sx := range []float64{-px, px} {
			for k := 0; k < 4; k++ {
				sy := py0 + (py1-py0)*float64(k)/3.0
				ms.aluminum.addCylinder(mnnpVec3{sx, sy, faceZ}, mnnpVec3{sx, sy, tubeZ}, tubeR*0.4, tubeR*0.4, 6, false, false)
			}
		}

		// Top and bottom accent neon bars
		mnnpAddNeonStroke(ms, accentNeon,
			mnnpVec3{-px * 0.72, py1 - 0.07, tubeZ},
			mnnpVec3{px * 0.72, py1 - 0.07, tubeZ},
			faceZ, tubeR*0.95,
		)
		mnnpAddNeonStroke(ms, accentNeon,
			mnnpVec3{-px * 0.72, py0 + 0.07, tubeZ},
			mnnpVec3{px * 0.72, py0 + 0.07, tubeZ},
			faceZ, tubeR*0.95,
		)

		// Stacked Kanji-style geometric neon glyphs
		glyphCount := int(math.Round(innerH / math.Max(innerW*0.88, 0.35)))
		if glyphCount < 3 {
			glyphCount = 3
		}
		if glyphCount > 6 {
			glyphCount = 6
		}
		usableH := innerH - 0.28
		if usableH < 0.4 {
			usableH = innerH * 0.8
		}
		cellH := usableH / float64(glyphCount)
		cellW := innerW * 0.82
		baseSeed := rng.intn(6)
		for i := 0; i < glyphCount; i++ {
			cy := (boxCY + usableH*0.5) - (float64(i)+0.5)*cellH
			glyphMat := glyphNeon
			if i == glyphCount-1 {
				glyphMat = accentNeon
			}
			mnnpAddKanjiGlyph(ms, glyphMat, 0, cy, cellW, cellH*0.86, faceZ, zSign*(faceInset*0.65+tubeR*1.2), tubeR, baseSeed+i)
		}
	}
}

// mnnpBuildMarquee builds a retro-futuristic horizontal storefront/rooftop neon arrow marquee.
func mnnpBuildMarquee(ms *mnnpMats, rng *mnnpRNG, w, d, h float64) {
	// Rooftop support stanchions raising the marquee slightly off the ground
	legH := math.Max(0.28, h*0.28)
	signCY := legH + h*0.5
	bodyW := w * 0.76
	arrowW := w - bodyW
	bodyCX := -arrowW * 0.5

	// Two steel support stanchions with bolted baseplates and rear diagonal braces
	legXs := []float64{bodyCX - bodyW*0.34, bodyCX + bodyW*0.34}
	for _, lx := range legXs {
		// Vertical steel column
		ms.steel.addBox(lx, legH*0.5+h*0.15, 0, 0.09, legH+h*0.30, 0.09)
		// Baseplate on y=0
		ms.rust.addBox(lx, 0.015, 0, 0.28, 0.03, 0.36)
		// Baseplate bolts
		for _, bx := range []float64{-0.10, 0.10} {
			for _, bz := range []float64{-0.13, 0.13} {
				ms.aluminum.addCylinder(
					mnnpVec3{lx + bx, 0.03, bz},
					mnnpVec3{lx + bx, 0.055, bz},
					0.012, 0.012, 6, false, true,
				)
			}
		}
		// Angled rear kicker strut
		ms.steel.addOrientedBox(
			mnnpVec3{lx, 0.03, -d*0.5 - 0.30},
			mnnpVec3{lx, signCY + h*0.18, -d * 0.45},
			0.055, 0.055,
		)
		ms.rust.addBox(lx, 0.015, -d*0.5-0.30, 0.18, 0.03, 0.18)
	}

	// Stepped main marquee cabinet
	bezel := math.Max(0.06, h*0.09)
	ms.steel.addBox(bodyCX, signCY, 0, bodyW, h, d*0.74)
	// Stepped outer flange around front & back
	ms.steel.addRectFrame(bodyCX, signCY, d*0.42, bodyW+0.06, h+0.06, bezel, d*0.18)
	ms.steel.addRectFrame(bodyCX, signCY, -d*0.42, bodyW+0.06, h+0.06, bezel, d*0.18)
	// Weathered top & bottom trim rails
	ms.rust.addBox(bodyCX, signCY+h*0.5+0.045, 0, bodyW+0.10, 0.04, d+0.04)
	ms.rust.addBox(bodyCX, signCY-h*0.5-0.045, 0, bodyW+0.10, 0.04, d+0.04)

	// Pointed neon arrowhead housing extending on +X side
	arrowBaseX := bodyCX + bodyW*0.5
	arrowTipX := arrowBaseX + arrowW
	arrowHalfH := h * 0.64
	// Stepped triangular arrowhead built from oriented steel beams + backing core
	ms.steel.addBox(arrowBaseX+arrowW*0.26, signCY, 0, arrowW*0.52, h*0.64, d*0.68)
	ms.steel.addOrientedBox(
		mnnpVec3{arrowBaseX - 0.02, signCY + arrowHalfH, 0},
		mnnpVec3{arrowTipX, signCY, 0},
		0.08, d*0.86,
	)
	ms.steel.addOrientedBox(
		mnnpVec3{arrowBaseX - 0.02, signCY - arrowHalfH, 0},
		mnnpVec3{arrowTipX, signCY, 0},
		0.08, d*0.86,
	)
	// Vertical arrow heel flanges
	ms.rust.addBox(arrowBaseX, signCY+h*0.5+0.08, 0, 0.07, arrowHalfH-h*0.5+0.08, d*0.84)
	ms.rust.addBox(arrowBaseX, signCY-h*0.5-0.08, 0, 0.07, arrowHalfH-h*0.5+0.08, d*0.84)

	// Glowing incandescent border bulbs along top and bottom marquee rims (front + back)
	bulbCount := int(math.Max(6, math.Round(bodyW/0.24)))
	bulbR := math.Max(0.024, h*0.026)
	for _, zSign := range []float64{1, -1} {
		rimZ := zSign * (d*0.5 + 0.015)
		for _, ySign := range []float64{-1, 1} {
			rimY := signCY + ySign*(h*0.5-bezel*0.42)
			for i := 0; i < bulbCount; i++ {
				t := float64(i) / float64(bulbCount-1)
				bx := (bodyCX - bodyW*0.46) + bodyW*0.92*t
				// Aluminum socket collar
				ms.aluminum.addCylinder(
					mnnpVec3{bx, rimY, rimZ - zSign*0.02},
					mnnpVec3{bx, rimY, rimZ + zSign*0.012},
					bulbR*0.82, bulbR*0.72, 8, false, false,
				)
				// Glowing amber incandescent bulb
				ms.amber.addSphere(mnnpVec3{bx, rimY, rimZ + zSign*(bulbR*0.85)}, bulbR, 8, 6)
			}
		}
	}

	// Glowing neon chevron arrows & horizontal framing bars on front & back
	tubeR := math.Max(0.018, h*0.018)
	primaryArrow := ms.cyan
	secondaryArrow := ms.magenta
	if rng.intn(2) == 1 {
		primaryArrow, secondaryArrow = ms.magenta, ms.cyan
	}
	for _, zSign := range []float64{1, -1} {
		faceZ := zSign * (d * 0.37)
		tubeZ := faceZ + zSign*(d*0.14+tubeR)

		// Outer arrow outline neon tube
		outline := []mnnpVec3{
			{bodyCX - bodyW*0.44, signCY + h*0.30, tubeZ},
			{arrowBaseX, signCY + h*0.30, tubeZ},
			{arrowBaseX, signCY + arrowHalfH*0.82, tubeZ},
			{arrowTipX - 0.08, signCY, tubeZ},
			{arrowBaseX, signCY - arrowHalfH*0.82, tubeZ},
			{arrowBaseX, signCY - h*0.30, tubeZ},
			{bodyCX - bodyW*0.44, signCY - h*0.30, tubeZ},
			{bodyCX - bodyW*0.44, signCY + h*0.30, tubeZ},
		}
		secondaryArrow.addTubePath(outline, tubeR, 8)

		// Marching chevron arrows (>>>) inside the marquee
		chevCount := 3 + rng.intn(2)
		chevStart := bodyCX - bodyW*0.34
		chevEnd := arrowBaseX + arrowW*0.34
		chevH := h * 0.22
		chevAdv := (chevEnd - chevStart) / float64(chevCount)
		for i := 0; i < chevCount; i++ {
			cx := chevStart + (float64(i)+0.35)*chevAdv
			chevMat := primaryArrow
			if i == chevCount-1 {
				chevMat = ms.amber
			}
			pts := []mnnpVec3{
				{cx - chevAdv*0.28, signCY + chevH, tubeZ},
				{cx + chevAdv*0.24, signCY, tubeZ},
				{cx - chevAdv*0.28, signCY - chevH, tubeZ},
			}
			chevMat.addTubePath(pts, tubeR*1.08, 8)
			// Standoff pins
			for _, pt := range pts {
				ms.aluminum.addCylinder(mnnpVec3{pt.x, pt.y, faceZ}, pt, tubeR*0.38, tubeR*0.38, 6, false, false)
			}
		}

		// Lime accent indicator bars on the tail edge
		tailX := bodyCX - bodyW*0.40
		mnnpAddNeonStroke(ms, ms.lime,
			mnnpVec3{tailX, signCY + h*0.18, tubeZ},
			mnnpVec3{tailX, signCY - h*0.18, tubeZ},
			faceZ, tubeR*0.85,
		)
	}

	// Side-mounted electrical junction box, aluminum conduits & rubber power cables on -X tail
	jboxX := bodyCX - bodyW*0.5 - 0.14
	jboxY := signCY - h*0.12
	ms.steel.addBox(jboxX, jboxY, 0, 0.22, 0.34, d*0.62)
	ms.rust.addBox(jboxX-0.115, jboxY, 0, 0.02, 0.26, d*0.48)
	ms.lime.addSphere(mnnpVec3{jboxX, jboxY + 0.11, d*0.31 + 0.014}, 0.016, 8, 6)

	ms.aluminum.addTubePath([]mnnpVec3{
		{jboxX, jboxY + 0.17, 0.04},
		{jboxX, signCY + h*0.35, 0.04},
		{bodyCX - bodyW*0.48, signCY + h*0.35, 0.04},
	}, 0.018, 8)
	ms.rubber.addCatenaryCable(
		mnnpVec3{jboxX, jboxY - 0.17, -0.04},
		mnnpVec3{legXs[0], legH * 0.45, -0.04},
		rng.rangeF(0.08, 0.16), 0.014, 8,
	)
}

// mnnpBuildWall builds a large cyberpunk rooftop/alleyway modular neon tube light wall grid.
func mnnpBuildWall(ms *mnnpMats, rng *mnnpRNG, w, d, h float64) {
	catwalkH := 0.26
	frameY0 := catwalkH
	frameH := math.Max(h-catwalkH, 1.2)
	frameCY := frameY0 + frameH*0.5
	trussZ := -d * 0.28

	// Steel truss backing frame: vertical columns + horizontal crossbars + diagonal X-bracing
	cols := 4
	if w < 2.6 {
		cols = 3
	}
	colXs := make([]float64, cols)
	for i := 0; i < cols; i++ {
		t := float64(i) / float64(cols-1)
		colXs[i] = -w*0.48 + w*0.96*t
		// Vertical H-column from y=0 to top
		ms.steel.addBox(colXs[i], h*0.5, trussZ, 0.085, h, 0.085)
		// Ground footplate
		ms.rust.addBox(colXs[i], 0.015, trussZ, 0.26, 0.03, 0.30)
		// Top lightning finial / antenna pin on outer columns
		if i == 0 || i == cols-1 {
			ms.aluminum.addCylinder(
				mnnpVec3{colXs[i], h, trussZ},
				mnnpVec3{colXs[i], h + 0.28, trussZ},
				0.016, 0.008, 6, false, true,
			)
		}
	}

	rows := 2
	if frameH > 3.2 {
		rows = 3
	}
	rowYs := make([]float64, rows+1)
	for r := 0; r <= rows; r++ {
		t := float64(r) / float64(rows)
		rowYs[r] = frameY0 + frameH*t
		ms.steel.addBox(0, rowYs[r], trussZ, w*0.98, 0.07, 0.075)
	}

	// Diagonal X-bracing struts across truss bays
	for c := 0; c < cols-1; c++ {
		for r := 0; r < rows; r++ {
			p00 := mnnpVec3{colXs[c], rowYs[r], trussZ}
			p10 := mnnpVec3{colXs[c+1], rowYs[r], trussZ}
			p01 := mnnpVec3{colXs[c], rowYs[r+1], trussZ}
			p11 := mnnpVec3{colXs[c+1], rowYs[r+1], trussZ}
			ms.aluminum.addOrientedBox(p00, p11, 0.028, 0.028)
			ms.aluminum.addOrientedBox(p10, p01, 0.028, 0.028)
		}
	}

	// Modular dark sheet-metal panel bays mounted in front of the truss
	panelZ := d * 0.08
	panelD := math.Max(0.10, d*0.26)
	faceZ := panelZ + panelD*0.5
	tubeR := math.Max(0.018, math.Min(w, frameH)*0.009)

	bayGap := 0.07
	for c := 0; c < cols-1; c++ {
		bx0, bx1 := colXs[c]+bayGap*0.5, colXs[c+1]-bayGap*0.5
		bw := bx1 - bx0
		bcx := (bx0 + bx1) * 0.5
		for r := 0; r < rows; r++ {
			by0, by1 := rowYs[r]+bayGap*0.5, rowYs[r+1]-bayGap*0.5
			bh := by1 - by0
			bcy := (by0 + by1) * 0.5

			// Panel housing & rusted corner plates
			ms.steel.addBox(bcx, bcy, panelZ, bw, bh, panelD)
			ms.steel.addRectFrame(bcx, bcy, faceZ+0.012, bw, bh, 0.045, 0.024)
			ms.rust.addBox(bx0+0.05, by1-0.05, faceZ+0.024, 0.08, 0.08, 0.014)
			ms.rust.addBox(bx1-0.05, by0+0.05, faceZ+0.024, 0.08, 0.08, 0.014)

			// Standoff brackets connecting panel back to truss
			ms.steel.addBox(bcx, bcy, (panelZ+trussZ)*0.5, 0.08, 0.08, math.Abs(panelZ-trussZ))

			// Procedural multi-color geometric neon tube artwork in each bay
			tubeZ := faceZ + 0.065
			bayIdx := c*rows + r
			matPrimary := ms.neonByIndex(bayIdx + rng.intn(4))
			matAccent := ms.neonByIndex(bayIdx + 2)
			pattern := (bayIdx + rng.intn(3)) % 3

			switch pattern {
			case 0:
				// Concentric neon frame + kanji emblem
				iw, ih := bw*0.78, bh*0.76
				rect := []mnnpVec3{
					{bcx - iw*0.5, bcy - ih*0.5, tubeZ},
					{bcx + iw*0.5, bcy - ih*0.5, tubeZ},
					{bcx + iw*0.5, bcy + ih*0.5, tubeZ},
					{bcx - iw*0.5, bcy + ih*0.5, tubeZ},
					{bcx - iw*0.5, bcy - ih*0.5, tubeZ},
				}
				matPrimary.addTubePath(rect, tubeR, 8)
				mnnpAddKanjiGlyph(ms, matAccent, bcx, bcy, iw*0.68, ih*0.68, faceZ, tubeZ-faceZ, tubeR*0.92, bayIdx+int(rng.intn(6)))
			case 1:
				// Equalizer / cyberpunk horizontal neon light bars
				bars := 5
				for k := 0; k < bars; k++ {
					t := (float64(k) + 0.5) / float64(bars)
					by := (bcy - bh*0.36) + bh*0.72*t
					span := bw * rng.rangeF(0.45, 0.80)
					barMat := matPrimary
					if k%2 == 1 {
						barMat = matAccent
					}
					mnnpAddNeonStroke(ms, barMat,
						mnnpVec3{bcx - span*0.5, by, tubeZ},
						mnnpVec3{bcx + span*0.5, by, tubeZ},
						faceZ, tubeR,
					)
				}
			default:
				// Diagonal cyberpunk slash chevrons + corner brackets
				iw, ih := bw*0.74, bh*0.70
				for s := -1; s <= 1; s++ {
					dx := float64(s) * iw * 0.24
					slashMat := matPrimary
					if s == 0 {
						slashMat = matAccent
					}
					mnnpAddNeonStroke(ms, slashMat,
						mnnpVec3{bcx + dx - iw*0.18, bcy - ih*0.42, tubeZ},
						mnnpVec3{bcx + dx + iw*0.18, bcy + ih*0.42, tubeZ},
						faceZ, tubeR*1.05,
					)
				}
				mnnpAddNeonStroke(ms, matAccent,
					mnnpVec3{bcx - iw*0.48, bcy + ih*0.48, tubeZ},
					mnnpVec3{bcx + iw*0.48, bcy + ih*0.48, tubeZ},
					faceZ, tubeR*0.85,
				)
			}
		}
	}

	// Horizontal aluminum conduit buses and two transformer boxes on the lower frame
	ms.aluminum.addCylinder(
		mnnpVec3{-w * 0.48, frameY0 + 0.08, panelZ - panelD*0.5 - 0.04},
		mnnpVec3{w * 0.48, frameY0 + 0.08, panelZ - panelD*0.5 - 0.04},
		0.022, 0.022, 8, true, true,
	)
	for _, txSign := range []float64{-1, 1} {
		txX := txSign * w * 0.32
		ms.steel.addBox(txX, frameY0+0.24, trussZ-0.12, 0.34, 0.40, 0.20)
		ms.lime.addSphere(mnnpVec3{txX + 0.11, frameY0 + 0.36, trussZ - 0.225}, 0.016, 8, 6)
		ms.rubber.addCatenaryCable(
			mnnpVec3{txX, frameY0 + 0.44, trussZ - 0.10},
			mnnpVec3{txX * 0.35, frameCY, trussZ - 0.05},
			rng.rangeF(0.10, 0.20), 0.015, 8,
		)
	}

	// Bottom maintenance catwalk grate & safety handrail in front of the wall
	catDepth := 0.52
	catZ := faceZ + catDepth*0.5 + 0.04
	// Catwalk deck support beams & slatted grate
	ms.steel.addBox(0, catwalkH-0.03, catZ, w*0.98, 0.05, catDepth)
	slatCount := 5
	for i := 0; i < slatCount; i++ {
		sz := (catZ - catDepth*0.42) + catDepth*0.84*float64(i)/float64(slatCount-1)
		ms.rust.addBox(0, catwalkH+0.008, sz, w*0.94, 0.016, 0.042)
	}
	// Catwalk support legs down to y=0
	for _, cx := range colXs {
		ms.steel.addBox(cx, catwalkH*0.5, catZ+catDepth*0.42, 0.06, catwalkH, 0.06)
		ms.rust.addBox(cx, 0.012, catZ+catDepth*0.42, 0.16, 0.024, 0.16)
	}
	// Safety handrail posts and two horizontal guardrails
	railZ := catZ + catDepth*0.45
	railH := math.Min(0.88, frameH*0.36)
	for _, cx := range colXs {
		ms.aluminum.addCylinder(
			mnnpVec3{cx, catwalkH, railZ},
			mnnpVec3{cx, catwalkH + railH, railZ},
			0.018, 0.018, 8, false, true,
		)
	}
	ms.aluminum.addCylinder(
		mnnpVec3{colXs[0], catwalkH + railH, railZ},
		mnnpVec3{colXs[len(colXs)-1], catwalkH + railH, railZ},
		0.020, 0.020, 8, true, true,
	)
	ms.aluminum.addCylinder(
		mnnpVec3{colXs[0], catwalkH + railH*0.52, railZ},
		mnnpVec3{colXs[len(colXs)-1], catwalkH + railH*0.52, railZ},
		0.015, 0.015, 8, true, true,
	)
}

func mnnpResolveDims(opts mnnpOptions) (float64, float64, float64) {
	var defW, defD, defH float64
	switch opts.Style {
	case "marquee":
		defW, defD, defH = 3.20, 0.42, 1.35
	case "wall":
		defW, defD, defH = 4.40, 0.48, 2.80
	default:
		defW, defD, defH = 0.90, 0.34, 3.40
	}
	w, d, h := opts.Width, opts.Depth, opts.Height
	if w <= 0 {
		w = defW
	}
	if d <= 0 {
		d = defD
	}
	if h <= 0 {
		h = defH
	}
	return w, d, h
}

func mnnpBuild(opts mnnpOptions) (*scenemodel.Built, mnnpReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mnnpDefaultStyle
	}
	switch style {
	case "vertical", "marquee", "wall":
	default:
		return nil, mnnpReport{}, fmt.Errorf("gen mesh neonpanel: unsupported style %q", style)
	}

	w, d, h := mnnpResolveDims(mnnpOptions{
		Style:  style,
		Width:  opts.Width,
		Depth:  opts.Depth,
		Height: opts.Height,
		Seed:   opts.Seed,
	})
	rng := mnnpNewRNG(opts.Seed)
	ms := mnnpNewMats()

	switch style {
	case "vertical":
		mnnpBuildVertical(ms, rng, w, d, h)
	case "marquee":
		mnnpBuildMarquee(ms, rng, w, d, h)
	case "wall":
		mnnpBuildWall(ms, rng, w, d, h)
	}

	// Ground geometry cleanly to y=0 and compute final bounds.
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		dy := float32(-minY)
		for _, sub := range ms.all() {
			for i := range sub.positions {
				sub.positions[i].Y += dy
			}
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range ms.all() {
		for _, p := range sub.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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

	matDefs := []struct {
		sub *mnnpSubmesh
		mat scenemodel.Material
	}{
		{
			sub: ms.steel,
			mat: scenemodel.Material{
				Name:      "neonpanel_steel",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1.0},
				Roughness: 0.62,
				Metallic:  0.78,
			},
		},
		{
			sub: ms.rust,
			mat: scenemodel.Material{
				Name:      "neonpanel_rust",
				BaseColor: math3d.Vec4{X: 0.24, Y: 0.14, Z: 0.10, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.35,
			},
		},
		{
			sub: ms.aluminum,
			mat: scenemodel.Material{
				Name:      "neonpanel_aluminum",
				BaseColor: math3d.Vec4{X: 0.64, Y: 0.67, Z: 0.71, W: 1.0},
				Roughness: 0.32,
				Metallic:  0.90,
			},
		},
		{
			sub: ms.rubber,
			mat: scenemodel.Material{
				Name:      "neonpanel_rubber",
				BaseColor: math3d.Vec4{X: 0.06, Y: 0.06, Z: 0.07, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.04,
			},
		},
		{
			sub: ms.magenta,
			mat: scenemodel.Material{
				Name:      "neonpanel_magenta",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.14, Z: 0.62, W: 1.0},
				Emissive:  math3d.Vec3{X: 2.4, Y: 0.28, Z: 1.45},
				Roughness: 0.14,
				Metallic:  0.05,
			},
		},
		{
			sub: ms.cyan,
			mat: scenemodel.Material{
				Name:      "neonpanel_cyan",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.90, Z: 1.0, W: 1.0},
				Emissive:  math3d.Vec3{X: 0.20, Y: 2.20, Z: 2.60},
				Roughness: 0.14,
				Metallic:  0.05,
			},
		},
		{
			sub: ms.amber,
			mat: scenemodel.Material{
				Name:      "neonpanel_amber",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.64, Z: 0.12, W: 1.0},
				Emissive:  math3d.Vec3{X: 2.50, Y: 1.45, Z: 0.22},
				Roughness: 0.16,
				Metallic:  0.05,
			},
		},
		{
			sub: ms.lime,
			mat: scenemodel.Material{
				Name:      "neonpanel_lime",
				BaseColor: math3d.Vec4{X: 0.48, Y: 1.0, Z: 0.16, W: 1.0},
				Emissive:  math3d.Vec3{X: 1.05, Y: 2.35, Z: 0.30},
				Roughness: 0.15,
				Metallic:  0.05,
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
	node := scene3d.NewNode("neonpanel")
	if err := root.AddChild(node); err != nil {
		return nil, mnnpReport{}, fmt.Errorf("gen mesh neonpanel: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"neonpanel": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "neonpanel",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mnnpReport{
		Style:     style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mnnpWriteGLB(outPath string, opts mnnpOptions) (mnnpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mnnpReport{}, errors.New("gen mesh neonpanel: output path is required")
	}

	built, rep, err := mnnpBuild(opts)
	if err != nil {
		return mnnpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mnnpReport{}, fmt.Errorf("gen mesh neonpanel: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mnnpReport{}, fmt.Errorf("gen mesh neonpanel: mkdir: %w", err)
	}
	if err := mnnpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mnnpReport{}, fmt.Errorf("gen mesh neonpanel: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mnnpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshneonpanel-*.tmp")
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
