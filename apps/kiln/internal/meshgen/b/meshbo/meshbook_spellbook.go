package meshbo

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mspbDefaultPreset = "lectern"
	mspbDefaultScale  = 1.0
	mspbDefaultColor  = "crimson"
	mspbDefaultSeed   = int64(1)
)

// mspbCommand builds the spellbook, spellbook-stack, chained, floating, lectern and altar styles of kiln gen mesh book, the models kiln gen mesh spellbook made before it was merged into book.
var mspbCommand = &clikit.Command{
	Name:   "meshbook",
	Define: mspbDefine,
}

type mspbReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"style"`
	Scale     float64    `json:"scale"`
	Open      bool       `json:"open"`
	Glow      bool       `json:"glow"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mspbResult struct {
	clikit.Result
	mspbReport
}

type mspbOptions struct {
	preset string
	scale  float64
	open   bool
	glow   bool
	color  string
	seed   int64
}

func mspbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		open    bool
		glow    bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mspbDefaultPreset, "spellbook `style`: lectern, closed, floating, chained, stack, or altar")
	fs.Float64Var(&scale, "scale", mspbDefaultScale, "uniform prop `scale` multiplier (> 0)")
	clikit.OpenSwitchVar(fs, &open, "open", true, "open `fraction`, 0 or 1: open fanned pages instead of clasped closed cover (defaults per style when omitted)")
	fs.BoolVar(&glow, "lit", true, "include glowing arcane sigil and gem accents")
	fs.StringVar(&color, "cover-color", mspbDefaultColor, "dyed leather cover `color`: crimson, indigo, emerald, obsidian, or leather")
	fs.Int64Var(&seed, "seed", mspbDefaultSeed, "deterministic PRNG `seed` for page flutter, stack rotation, and rune variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh book takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh book needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "lectern", "closed", "floating", "chained", "stack", "altar":
		default:
			return clikit.Usagef("-style must be lectern, closed, floating, chained, stack, or altar, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "crimson", "indigo", "emerald", "obsidian", "leather":
		default:
			return clikit.Usagef("-cover-color must be crimson, indigo, emerald, obsidian, or leather, got %q", color)
		}

		openSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "open" {
				openSet = true
			}
		})
		effectiveOpen := open
		if !openSet {
			switch preset {
			case "closed", "chained", "stack":
				effectiveOpen = false
			default:
				effectiveOpen = true
			}
		}

		opts := mspbOptions{
			preset: preset,
			scale:  scale,
			open:   effectiveOpen,
			glow:   glow,
			color:  color,
			seed:   seed,
		}

		built, rep, err := mspbBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh book: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh book: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh book: write %s: %w", outPath, err)
		}
		rep.Output = outPath

		doc := mspbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbook"},
			mspbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, color=%s, open=%t, glow=%t, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Open, rep.Glow, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mspbRNG is a deterministic xorshift64* generator for subtle procedural variation.
type mspbRNG struct {
	state uint64
}

func mspbNewRNG(seed int64) *mspbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mspbRNG{state: s}
}

func (r *mspbRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mspbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mspbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mspbVec3 is a 64-bit 3D vector used during mesh construction.
type mspbVec3 struct {
	X, Y, Z float64
}

func (v mspbVec3) add(o mspbVec3) mspbVec3 { return mspbVec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z} }
func (v mspbVec3) sub(o mspbVec3) mspbVec3 { return mspbVec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z} }
func (v mspbVec3) scale(s float64) mspbVec3 {
	return mspbVec3{v.X * s, v.Y * s, v.Z * s}
}
func (v mspbVec3) dot(o mspbVec3) float64 { return v.X*o.X + v.Y*o.Y + v.Z*o.Z }
func (v mspbVec3) cross(o mspbVec3) mspbVec3 {
	return mspbVec3{
		v.Y*o.Z - v.Z*o.Y,
		v.Z*o.X - v.X*o.Z,
		v.X*o.Y - v.Y*o.X,
	}
}
func (v mspbVec3) len() float64 { return math.Sqrt(v.X*v.X + v.Y*v.Y + v.Z*v.Z) }
func (v mspbVec3) norm() mspbVec3 {
	l := v.len()
	if l < 1e-12 {
		return mspbVec3{0, 1, 0}
	}
	return mspbVec3{v.X / l, v.Y / l, v.Z / l}
}

func (v mspbVec3) rotX(a float64) mspbVec3 {
	if a == 0 {
		return v
	}
	c, s := math.Cos(a), math.Sin(a)
	return mspbVec3{v.X, v.Y*c - v.Z*s, v.Y*s + v.Z*c}
}

func (v mspbVec3) rotY(a float64) mspbVec3 {
	if a == 0 {
		return v
	}
	c, s := math.Cos(a), math.Sin(a)
	return mspbVec3{v.X*c + v.Z*s, v.Y, -v.X*s + v.Z*c}
}

func (v mspbVec3) rotZ(a float64) mspbVec3 {
	if a == 0 {
		return v
	}
	c, s := math.Cos(a), math.Sin(a)
	return mspbVec3{v.X*c - v.Y*s, v.X*s + v.Y*c, v.Z}
}

// mspbXform applies Euler rotations (Z then X then Y) followed by translation.
type mspbXform struct {
	Pos              mspbVec3
	RotX, RotY, RotZ float64
}

func (x mspbXform) point(p mspbVec3) mspbVec3 {
	return p.rotZ(x.RotZ).rotX(x.RotX).rotY(x.RotY).add(x.Pos)
}

func (x mspbXform) normal(n mspbVec3) mspbVec3 {
	return n.rotZ(x.RotZ).rotX(x.RotX).rotY(x.RotY).norm()
}

// mspbSubmesh accumulates indexed triangles for a single PBR material slot.
type mspbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mspbSubmesh) addVertex(p, n mspbVec3, u, v float64) uint32 {
	n = n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.X), Y: float32(n.Y), Z: float32(n.Z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mspbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mspbSubmesh) addQuad(a, b, c, d mspbVec3, u0, v0, u1, v1 float64) {
	n := b.sub(a).cross(c.sub(a)).norm()
	i0 := m.addVertex(a, n, u0, v0)
	i1 := m.addVertex(b, n, u1, v0)
	i2 := m.addVertex(c, n, u1, v1)
	i3 := m.addVertex(d, n, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mspbSubmesh) addBox(xf mspbXform, center, size mspbVec3) {
	hx, hy, hz := size.X*0.5, size.Y*0.5, size.Z*0.5
	c := center
	p := func(dx, dy, dz float64) mspbVec3 {
		return xf.point(mspbVec3{c.X + dx, c.Y + dy, c.Z + dz})
	}
	// +Y top
	m.addQuad(p(-hx, hy, hz), p(hx, hy, hz), p(hx, hy, -hz), p(-hx, hy, -hz), 0, 0, 1, 1)
	// -Y bottom
	m.addQuad(p(-hx, -hy, -hz), p(hx, -hy, -hz), p(hx, -hy, hz), p(-hx, -hy, hz), 0, 0, 1, 1)
	// +Z front
	m.addQuad(p(-hx, -hy, hz), p(hx, -hy, hz), p(hx, hy, hz), p(-hx, hy, hz), 0, 0, 1, 1)
	// -Z back
	m.addQuad(p(hx, -hy, -hz), p(-hx, -hy, -hz), p(-hx, hy, -hz), p(hx, hy, -hz), 0, 0, 1, 1)
	// +X right
	m.addQuad(p(hx, -hy, hz), p(hx, -hy, -hz), p(hx, hy, -hz), p(hx, hy, hz), 0, 0, 1, 1)
	// -X left
	m.addQuad(p(-hx, -hy, -hz), p(-hx, -hy, hz), p(-hx, hy, hz), p(-hx, hy, -hz), 0, 0, 1, 1)
}

func (m *mspbSubmesh) addCylinder(xf mspbXform, center mspbVec3, rBot, rTop, height float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	y0 := center.Y - height*0.5
	y1 := center.Y + height*0.5
	slope := (rBot - rTop) / math.Max(height, 1e-6)

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2 * math.Pi
		a1 := t1 * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pb0 := xf.point(mspbVec3{center.X + rBot*c0, y0, center.Z + rBot*s0})
		pb1 := xf.point(mspbVec3{center.X + rBot*c1, y0, center.Z + rBot*s1})
		pt1 := xf.point(mspbVec3{center.X + rTop*c1, y1, center.Z + rTop*s1})
		pt0 := xf.point(mspbVec3{center.X + rTop*c0, y1, center.Z + rTop*s0})

		n0 := xf.normal(mspbVec3{c0, slope, s0})
		n1 := xf.normal(mspbVec3{c1, slope, s1})

		i0 := m.addVertex(pb0, n0, t0, 0)
		i1 := m.addVertex(pb1, n1, t1, 0)
		i2 := m.addVertex(pt1, n1, t1, 1)
		i3 := m.addVertex(pt0, n0, t0, 1)
		m.addTri(i0, i2, i1)
		m.addTri(i0, i3, i2)
	}

	if rTop > 1e-6 {
		nTop := xf.normal(mspbVec3{0, 1, 0})
		cTop := m.addVertex(xf.point(mspbVec3{center.X, y1, center.Z}), nTop, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			p0 := xf.point(mspbVec3{center.X + rTop*math.Cos(a0), y1, center.Z + rTop*math.Sin(a0)})
			p1 := xf.point(mspbVec3{center.X + rTop*math.Cos(a1), y1, center.Z + rTop*math.Sin(a1)})
			v0 := m.addVertex(p0, nTop, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := m.addVertex(p1, nTop, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			m.addTri(cTop, v1, v0)
		}
	}

	if rBot > 1e-6 {
		nBot := xf.normal(mspbVec3{0, -1, 0})
		cBot := m.addVertex(xf.point(mspbVec3{center.X, y0, center.Z}), nBot, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			p0 := xf.point(mspbVec3{center.X + rBot*math.Cos(a0), y0, center.Z + rBot*math.Sin(a0)})
			p1 := xf.point(mspbVec3{center.X + rBot*math.Cos(a1), y0, center.Z + rBot*math.Sin(a1)})
			v0 := m.addVertex(p0, nBot, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := m.addVertex(p1, nBot, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			m.addTri(cBot, v0, v1)
		}
	}
}

func (m *mspbSubmesh) addTorus(xf mspbXform, center mspbVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 {
		majSegs = 6
	}
	if minSegs < 4 {
		minSegs = 4
	}
	base := uint32(len(m.positions))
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
			localP := mspbVec3{
				center.X + r*ct,
				center.Y + minorR*sp,
				center.Z + r*st,
			}
			localN := mspbVec3{cp * ct, sp, cp * st}
			m.addVertex(xf.point(localP), xf.normal(localN), u, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := base + uint32(i+1)*stride + uint32(j)
			c := base + uint32(i+1)*stride + uint32(j+1)
			d := base + uint32(i)*stride + uint32(j+1)
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

func (m *mspbSubmesh) addOctaGem(xf mspbXform, center mspbVec3, rx, ry, rz float64) {
	top := xf.point(center.add(mspbVec3{0, ry, 0}))
	bot := xf.point(center.add(mspbVec3{0, -ry, 0}))
	const sides = 8
	ring := make([]mspbVec3, sides)
	for i := 0; i < sides; i++ {
		a := float64(i) / float64(sides) * 2 * math.Pi
		ring[i] = xf.point(center.add(mspbVec3{rx * math.Cos(a), 0, rz * math.Sin(a)}))
	}
	for i := 0; i < sides; i++ {
		p0 := ring[i]
		p1 := ring[(i+1)%sides]
		nTop := p1.sub(top).cross(p0.sub(top)).norm()
		i0 := m.addVertex(top, nTop, 0.5, 1)
		i1 := m.addVertex(p1, nTop, 1, 0.5)
		i2 := m.addVertex(p0, nTop, 0, 0.5)
		m.addTri(i0, i1, i2)

		nBot := p0.sub(bot).cross(p1.sub(bot)).norm()
		j0 := m.addVertex(bot, nBot, 0.5, 0)
		j1 := m.addVertex(p0, nBot, 0, 0.5)
		j2 := m.addVertex(p1, nBot, 1, 0.5)
		m.addTri(j0, j1, j2)
	}
}

func (m *mspbSubmesh) addBar(xf mspbXform, p0, p1 mspbVec3, thickness float64) {
	d := p1.sub(p0)
	length := d.len()
	if length < 1e-6 {
		return
	}
	dir := d.scale(1.0 / length)
	up := mspbVec3{0, 1, 0}
	if math.Abs(dir.dot(up)) > 0.95 {
		up = mspbVec3{1, 0, 0}
	}
	side := dir.cross(up).norm().scale(thickness * 0.5)
	ortho := side.cross(dir).norm().scale(thickness * 0.5)

	c := func(base mspbVec3, sx, oy float64) mspbVec3 {
		return xf.point(base.add(side.scale(sx)).add(ortho.scale(oy)))
	}
	a0, a1, a2, a3 := c(p0, -1, -1), c(p0, 1, -1), c(p0, 1, 1), c(p0, -1, 1)
	b0, b1, b2, b3 := c(p1, -1, -1), c(p1, 1, -1), c(p1, 1, 1), c(p1, -1, 1)

	m.addQuad(a0, a1, b1, b0, 0, 0, 1, 1)
	m.addQuad(a2, a1, b1, b2, 1, 0, 0, 1)
	m.addQuad(a3, a2, b2, b3, 1, 0, 0, 1)
	m.addQuad(a0, a3, b3, b0, 1, 0, 0, 1)
	m.addQuad(a3, a2, a1, a0, 0, 0, 1, 1)
	m.addQuad(b0, b1, b2, b3, 0, 0, 1, 1)
}

// addCurvedPageSheet builds a solid curved parchment sheet arching from the spine outward.
// side is +1 for right pages or -1 for left pages.
func (m *mspbSubmesh) addCurvedPageSheet(xf mspbXform, side, width, depth, thickness, archHeight, liftY float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	hz := depth * 0.5
	topPts := make([]mspbVec3, segs+1)
	botPts := make([]mspbVec3, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		x := side * t * width
		// Smooth parchment arch: rises steeply near spine, settles gently toward fore-edge.
		arch := archHeight*math.Sin(t*math.Pi) + liftY*t*t
		topPts[i] = mspbVec3{x, arch + thickness*0.5, 0}
		botPts[i] = mspbVec3{x, arch - thickness*0.5, 0}
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		t0, t1 := topPts[i], topPts[i+1]
		b0, b1 := botPts[i], botPts[i+1]

		tp0f := xf.point(mspbVec3{t0.X, t0.Y, hz})
		tp1f := xf.point(mspbVec3{t1.X, t1.Y, hz})
		tp1b := xf.point(mspbVec3{t1.X, t1.Y, -hz})
		tp0b := xf.point(mspbVec3{t0.X, t0.Y, -hz})

		bp0f := xf.point(mspbVec3{b0.X, b0.Y, hz})
		bp1f := xf.point(mspbVec3{b1.X, b1.Y, hz})
		bp1b := xf.point(mspbVec3{b1.X, b1.Y, -hz})
		bp0b := xf.point(mspbVec3{b0.X, b0.Y, -hz})

		if side > 0 {
			m.addQuad(tp0f, tp1f, tp1b, tp0b, u0, 0, u1, 1)
			m.addQuad(bp0b, bp1b, bp1f, bp0f, u0, 0, u1, 1)
			m.addQuad(bp0f, bp1f, tp1f, tp0f, u0, 0, u1, 1)
			m.addQuad(bp1b, bp0b, tp0b, tp1b, u0, 0, u1, 1)
		} else {
			m.addQuad(tp1f, tp0f, tp0b, tp1b, u0, 0, u1, 1)
			m.addQuad(bp1b, bp0b, bp0f, bp1f, u0, 0, u1, 1)
			m.addQuad(bp1f, bp0f, tp0f, tp1f, u0, 0, u1, 1)
			m.addQuad(bp0b, bp1b, tp1b, tp0b, u0, 0, u1, 1)
		}
	}

	// Outer fore-edge cap.
	tEnd, bEnd := topPts[segs], botPts[segs]
	p0 := xf.point(mspbVec3{bEnd.X, bEnd.Y, hz})
	p1 := xf.point(mspbVec3{bEnd.X, bEnd.Y, -hz})
	p2 := xf.point(mspbVec3{tEnd.X, tEnd.Y, -hz})
	p3 := xf.point(mspbVec3{tEnd.X, tEnd.Y, hz})
	if side > 0 {
		m.addQuad(p0, p1, p2, p3, 0, 0, 1, 1)
	} else {
		m.addQuad(p1, p0, p3, p2, 0, 0, 1, 1)
	}
}

func (m *mspbSubmesh) addRibbonStrip(xf mspbXform, pts []mspbVec3, width, thickness float64) {
	if len(pts) < 2 {
		return
	}
	hw := width * 0.5
	ht := thickness * 0.5
	for i := 0; i < len(pts)-1; i++ {
		p0, p1 := pts[i], pts[i+1]
		u0 := float64(i) / float64(len(pts)-1)
		u1 := float64(i+1) / float64(len(pts)-1)

		dir := p1.sub(p0).norm()
		up := mspbVec3{0, 1, 0}
		if math.Abs(dir.dot(up)) > 0.92 {
			up = mspbVec3{0, 0, 1}
		}
		nrm := dir.cross(mspbVec3{1, 0, 0}).norm()
		if nrm.len() < 0.5 {
			nrm = up
		}

		t0l := xf.point(p0.add(mspbVec3{-hw, 0, 0}).add(nrm.scale(ht)))
		t0r := xf.point(p0.add(mspbVec3{hw, 0, 0}).add(nrm.scale(ht)))
		t1r := xf.point(p1.add(mspbVec3{hw, 0, 0}).add(nrm.scale(ht)))
		t1l := xf.point(p1.add(mspbVec3{-hw, 0, 0}).add(nrm.scale(ht)))

		b0l := xf.point(p0.add(mspbVec3{-hw, 0, 0}).add(nrm.scale(-ht)))
		b0r := xf.point(p0.add(mspbVec3{hw, 0, 0}).add(nrm.scale(-ht)))
		b1r := xf.point(p1.add(mspbVec3{hw, 0, 0}).add(nrm.scale(-ht)))
		b1l := xf.point(p1.add(mspbVec3{-hw, 0, 0}).add(nrm.scale(-ht)))

		m.addQuad(t0r, t0l, t1l, t1r, 1, u0, 0, u1)
		m.addQuad(b0l, b0r, b1r, b1l, 1, u0, 0, u1)
		m.addQuad(b1r, b0r, t0r, t1r, 1, u0, 0, u1)
		m.addQuad(b0l, b1l, t1l, t0l, 1, u0, 0, u1)
	}
}

// mspbBuilder groups the 6 PBR material submeshes for a spellbook prop.
type mspbBuilder struct {
	leather   mspbSubmesh
	parchment mspbSubmesh
	brass     mspbSubmesh
	ribbon    mspbSubmesh
	arcane    mspbSubmesh
	wood      mspbSubmesh
}

func (b *mspbBuilder) addArcaneSigil(xf mspbXform, center mspbVec3, radius float64, rng *mspbRNG) {
	// Outer and inner concentric rune rings.
	b.arcane.addTorus(xf, center, radius, radius*0.042, 28, 6)
	b.arcane.addTorus(xf, center, radius*0.68, radius*0.03, 24, 6)

	// Inscribed hexagram (two interlocked equilateral triangles).
	barT := radius * 0.045
	for tri := 0; tri < 2; tri++ {
		offset := float64(tri) * math.Pi / 3.0
		var verts [3]mspbVec3
		for k := 0; k < 3; k++ {
			a := offset + float64(k)*2.0*math.Pi/3.0
			verts[k] = center.add(mspbVec3{radius * 0.92 * math.Cos(a), 0, radius * 0.92 * math.Sin(a)})
		}
		for k := 0; k < 3; k++ {
			b.arcane.addBar(xf, verts[k], verts[(k+1)%3], barT)
		}
	}

	// Central hovering faceted arcane crystal.
	b.arcane.addOctaGem(xf, center.add(mspbVec3{0, radius * 0.14, 0}), radius*0.16, radius*0.28, radius*0.16)

	// Orbiting rune shards.
	for i := 0; i < 6; i++ {
		a := float64(i)*math.Pi/3.0 + rng.rangeF(-0.08, 0.08)
		r := radius * rng.rangeF(1.12, 1.24)
		dy := rng.rangeF(-radius*0.08, radius*0.12)
		p := center.add(mspbVec3{r * math.Cos(a), dy, r * math.Sin(a)})
		b.arcane.addOctaGem(xf, p, radius*0.055, radius*0.11, radius*0.055)
	}
}

func (b *mspbBuilder) addChainStrand(xf mspbXform, p0, p1 mspbVec3, links int, linkR, wireR float64) {
	if links < 2 {
		links = 2
	}
	dir := p1.sub(p0)
	yaw := math.Atan2(dir.X, dir.Z)
	horiz := math.Hypot(dir.X, dir.Z)
	pitch := -math.Atan2(dir.Y, horiz)

	for i := 0; i < links; i++ {
		t := (float64(i) + 0.5) / float64(links)
		pos := p0.add(dir.scale(t))
		linkXF := mspbXform{
			Pos:  xf.point(pos),
			RotX: xf.RotX + pitch,
			RotY: xf.RotY + yaw,
			RotZ: xf.RotZ,
		}
		if i%2 == 0 {
			linkXF.RotZ += math.Pi * 0.5
		}
		b.brass.addTorus(linkXF, mspbVec3{}, linkR, wireR, 12, 5)
	}
}

// addClosedBook constructs a heavy embossed leather-bound medieval grimoire centered on XZ with bottom at local Y=0.
func (b *mspbBuilder) addClosedBook(xf mspbXform, w, h, d float64, withGem, withClasp, withLock, glow bool, rng *mspbRNG) {
	coverT := h * 0.13
	pageH := h - 2*coverT
	pageW := w * 0.90
	pageD := d * 0.92
	pageX := (w - pageW) * 0.25

	// Bottom and top leather cover boards.
	b.leather.addBox(xf, mspbVec3{0, coverT * 0.5, 0}, mspbVec3{w, coverT, d})
	b.leather.addBox(xf, mspbVec3{0, h - coverT*0.5, 0}, mspbVec3{w, coverT, d})

	// Rounded leather spine along -X.
	spineW := w * 0.08
	b.leather.addBox(xf, mspbVec3{-w*0.5 + spineW*0.35, h * 0.5, 0}, mspbVec3{spineW, h * 1.02, d})

	// 5 raised spine bands with thin brass accent ribs.
	for i := 0; i < 5; i++ {
		z := -d*0.38 + float64(i)*(d*0.76/4.0)
		b.leather.addBox(xf, mspbVec3{-w*0.5 - spineW*0.18, h * 0.5, z}, mspbVec3{spineW * 0.45, h * 0.96, d * 0.045})
		b.brass.addBox(xf, mspbVec3{-w*0.5 - spineW*0.26, h * 0.5, z}, mspbVec3{spineW * 0.25, h * 0.92, d * 0.02})
	}

	// Thick recessed aged parchment page block (stepped slightly to suggest layered leaves).
	b.parchment.addBox(xf, mspbVec3{pageX, h * 0.5, 0}, mspbVec3{pageW, pageH, pageD})
	for i := 1; i <= 3; i++ {
		ly := coverT + pageH*float64(i)/4.0
		b.parchment.addBox(xf, mspbVec3{pageX + 0.002, ly, 0}, mspbVec3{pageW + 0.003, pageH * 0.06, pageD + 0.003})
	}

	// Embossed leather border frame on top cover.
	frameH := coverT * 0.45
	frameY := h + frameH*0.5
	frameW := w * 0.055
	b.leather.addBox(xf, mspbVec3{0, frameY, d*0.5 - frameW*1.6}, mspbVec3{w * 0.78, frameH, frameW})
	b.leather.addBox(xf, mspbVec3{0, frameY, -d*0.5 + frameW*1.6}, mspbVec3{w * 0.78, frameH, frameW})
	b.leather.addBox(xf, mspbVec3{w*0.5 - frameW*1.6, frameY, 0}, mspbVec3{frameW, frameH, d * 0.78})
	b.leather.addBox(xf, mspbVec3{-w*0.5 + frameW*2.2, frameY, 0}, mspbVec3{frameW, frameH, d * 0.78})

	// Ornate brass corner plates & studs on all 4 corners (top & bottom).
	cornerLen := math.Min(w, d) * 0.20
	cornerW := cornerLen * 0.34
	cornerT := coverT * 0.55
	for _, sy := range []float64{1, -1} {
		cy := h + cornerT*0.4
		if sy < 0 {
			cy = -cornerT * 0.3
		}
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				ex := sx * (w*0.5 - cornerLen*0.5)
				ez := sz * (d*0.5 - cornerW*0.5)
				b.brass.addBox(xf, mspbVec3{ex, cy, ez}, mspbVec3{cornerLen, cornerT, cornerW})

				ex2 := sx * (w*0.5 - cornerW*0.5)
				ez2 := sz * (d*0.5 - cornerLen*0.5)
				b.brass.addBox(xf, mspbVec3{ex2, cy, ez2}, mspbVec3{cornerW, cornerT, cornerLen})

				// Corner dome boss stud.
				if sy > 0 {
					b.brass.addOctaGem(xf, mspbVec3{sx * (w*0.5 - cornerW*0.6), h + cornerT*1.0, sz * (d*0.5 - cornerW*0.6)}, cornerW*0.35, cornerT*0.65, cornerW*0.35)
				}
			}
		}
	}

	// Central brass bezel and faceted arcane gem on top cover.
	if withGem {
		gx := w * 0.04
		bezelR := math.Min(w, d) * 0.14
		b.brass.addCylinder(xf, mspbVec3{gx, h + coverT*0.4, 0}, bezelR*1.12, bezelR*0.92, coverT*0.8, 8)
		if glow {
			b.arcane.addOctaGem(xf, mspbVec3{gx, h + coverT*1.05, 0}, bezelR*0.72, coverT*1.15, bezelR*0.72)
		} else {
			b.brass.addOctaGem(xf, mspbVec3{gx, h + coverT*0.95, 0}, bezelR*0.68, coverT*0.9, bezelR*0.68)
		}
	}

	// Hinged brass fore-edge clasps along +X.
	if withClasp {
		claspD := d * 0.08
		claspT := coverT * 0.6
		for _, sz := range []float64{-0.26, 0.26} {
			cz := sz * d
			// Top strap
			b.brass.addBox(xf, mspbVec3{w*0.5 - w*0.07, h + claspT*0.45, cz}, mspbVec3{w * 0.16, claspT, claspD})
			// Vertical fore-edge latch
			b.brass.addBox(xf, mspbVec3{w*0.5 + claspT*0.4, h * 0.5, cz}, mspbVec3{claspT, h * 1.06, claspD})
			// Bottom catch
			b.brass.addBox(xf, mspbVec3{w*0.5 - w*0.04, -claspT * 0.2, cz}, mspbVec3{w * 0.10, claspT, claspD})
		}
	}

	// Optional heavy hinged brass lock at center fore-edge.
	if withLock {
		b.brass.addBox(xf, mspbVec3{w*0.5 + coverT*0.85, h * 0.5, 0}, mspbVec3{coverT * 1.5, h * 0.72, d * 0.14})
		b.brass.addCylinder(xf, mspbVec3{w*0.5 + coverT*1.65, h * 0.5, 0}, d*0.025, d*0.025, coverT*0.5, 8)
	}

	// Silk bookmark ribbon peeking out from the bottom page edge (+Z).
	jitter := rng.rangeF(-0.02, 0.02)
	rPts := []mspbVec3{
		{pageX + jitter*w, h * 0.45, d * 0.42},
		{pageX + jitter*w, h * 0.30, d * 0.54},
		{pageX + jitter*w + 0.012, h * 0.08, d * 0.63},
		{pageX + jitter*w + 0.018, h * 0.03, d * 0.70},
	}
	b.ribbon.addRibbonStrip(xf, rPts, w*0.075, h*0.04)
}

// addOpenBook constructs a thick open leather spellbook with curved parchment pages,
// fanned leaves, brass corner bosses, bookmark ribbon, and optional hovering arcane sigil.
func (b *mspbBuilder) addOpenBook(xf mspbXform, halfW, thick, depth, flutter float64, glow bool, rng *mspbRNG) {
	coverT := thick * 0.22
	boardTilt := 0.12 // ~7 degrees upward splay

	// Central spine cradle along Z.
	spineW := halfW * 0.18
	b.leather.addBox(xf, mspbVec3{0, coverT * 0.5, 0}, mspbVec3{spineW, coverT * 1.35, depth * 1.02})
	for i := 0; i < 4; i++ {
		z := -depth*0.36 + float64(i)*(depth*0.72/3.0)
		b.brass.addBox(xf, mspbVec3{0, -coverT * 0.12, z}, mspbVec3{spineW * 0.9, coverT * 0.35, depth * 0.03})
	}

	// Left and right leather cover boards + brass corner bosses.
	for _, side := range []float64{-1, 1} {
		boardXF := mspbXform{
			Pos:  xf.point(mspbVec3{side * spineW * 0.4, coverT * 0.4, 0}),
			RotX: xf.RotX,
			RotY: xf.RotY,
			RotZ: xf.RotZ + side*boardTilt,
		}
		b.leather.addBox(boardXF, mspbVec3{side * halfW * 0.5, 0, 0}, mspbVec3{halfW, coverT, depth})

		// Outer brass corner plates.
		cLen := halfW * 0.26
		cW := cLen * 0.34
		for _, sz := range []float64{-1, 1} {
			b.brass.addBox(boardXF, mspbVec3{side * (halfW - cLen*0.5), -coverT * 0.15, sz * (depth*0.5 - cW*0.5)}, mspbVec3{cLen, coverT * 1.25, cW})
			b.brass.addBox(boardXF, mspbVec3{side * (halfW - cW*0.5), -coverT * 0.15, sz * (depth*0.5 - cLen*0.5)}, mspbVec3{cW, coverT * 1.25, cLen})
		}
	}

	// Left and right thick curved parchment page blocks.
	pageW := halfW * 0.91
	pageD := depth * 0.91
	blockH := thick * 0.72
	for _, side := range []float64{-1, 1} {
		// Lower solid page block resting on the splayed cover.
		baseXF := mspbXform{
			Pos:  xf.point(mspbVec3{side * spineW * 0.2, coverT * 1.0, 0}),
			RotX: xf.RotX,
			RotY: xf.RotY,
			RotZ: xf.RotZ + side*boardTilt,
		}
		b.parchment.addCurvedPageSheet(baseXF, side, pageW, pageD, blockH, thick*0.42, 0.0, 10)

		// 3 fanned / fluttering individual curved parchment leaves above each block.
		for k := 0; k < 3; k++ {
			kf := float64(k + 1)
			leafLift := (0.012*kf + flutter*0.045*kf) + rng.rangeF(-0.004, 0.006)
			leafArch := thick*(0.48+0.12*kf) + flutter*0.02*kf
			leafXF := mspbXform{
				Pos:  xf.point(mspbVec3{side * spineW * 0.12, coverT*1.0 + blockH*0.52 + 0.004*kf, 0}),
				RotX: xf.RotX,
				RotY: xf.RotY,
				RotZ: xf.RotZ + side*(boardTilt+0.025*kf),
			}
			b.parchment.addCurvedPageSheet(leafXF, side, pageW*(0.97-0.02*kf), pageD*(0.98-0.01*kf), thick*0.045, leafArch, leafLift, 10)
		}
	}

	// Silk bookmark ribbon draped from central gutter over the front edge (+Z).
	rPts := []mspbVec3{
		{0.0, coverT + blockH*0.72, -depth * 0.35},
		{0.004, coverT + blockH*0.75, depth * 0.15},
		{0.012, coverT + blockH*0.62, depth * 0.46},
		{0.018, coverT + blockH*0.18, depth * 0.56},
		{0.022, -coverT * 1.4, depth * 0.62},
	}
	b.ribbon.addRibbonStrip(xf, rPts, halfW*0.11, thick*0.05)

	// Hovering glowing arcane sigil above the open pages.
	if glow {
		sigilH := thick*2.4 + halfW*0.62
		b.addArcaneSigil(xf, mspbVec3{0, sigilH, 0}, halfW*0.62, rng)
	}
}

func mspbBuildLectern(b *mspbBuilder, opts mspbOptions, rng *mspbRNG) {
	// Broad stepped octagonal/square carved oak base plinth.
	b.wood.addBox(mspbXform{}, mspbVec3{0, 0.035, 0}, mspbVec3{0.62, 0.07, 0.56})
	b.wood.addBox(mspbXform{}, mspbVec3{0, 0.095, 0}, mspbVec3{0.48, 0.05, 0.44})
	b.brass.addBox(mspbXform{}, mspbVec3{0, 0.072, 0}, mspbVec3{0.52, 0.012, 0.48})

	// 4 carved corner feet blocks.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.wood.addBox(mspbXform{}, mspbVec3{sx * 0.27, 0.02, sz * 0.24}, mspbVec3{0.10, 0.04, 0.10})
		}
	}

	// Turned central pedestal column with decorative collars and 4 buttress ribs.
	b.wood.addCylinder(mspbXform{}, mspbVec3{0, 0.52, 0}, 0.11, 0.085, 0.80, 12)
	b.wood.addCylinder(mspbXform{}, mspbVec3{0, 0.22, 0}, 0.14, 0.11, 0.08, 12)
	b.wood.addCylinder(mspbXform{}, mspbVec3{0, 0.86, 0}, 0.095, 0.145, 0.10, 12)
	b.brass.addTorus(mspbXform{}, mspbVec3{0, 0.26, 0}, 0.125, 0.014, 16, 6)
	b.brass.addTorus(mspbXform{}, mspbVec3{0, 0.82, 0}, 0.105, 0.014, 16, 6)

	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ribXF := mspbXform{RotY: ang}
		b.wood.addBox(ribXF, mspbVec3{0.135, 0.26, 0}, mspbVec3{0.08, 0.28, 0.045})
	}

	// Sloped wooden reading desk tray tilted ~24 degrees toward +Z (reader).
	deskTilt := 0.42
	deskXF := mspbXform{Pos: mspbVec3{0, 0.96, 0.02}, RotX: deskTilt}
	b.wood.addBox(deskXF, mspbVec3{0, -0.02, 0}, mspbVec3{0.68, 0.04, 0.46})
	// Raised lower book-stop lip along front (+Z) of desk.
	b.wood.addBox(deskXF, mspbVec3{0, 0.018, 0.215}, mspbVec3{0.68, 0.042, 0.03})
	// Brass corner accents on lectern tray.
	for _, sx := range []float64{-1, 1} {
		b.brass.addBox(deskXF, mspbVec3{sx * 0.32, 0.005, 0.215}, mspbVec3{0.05, 0.055, 0.036})
		b.brass.addBox(deskXF, mspbVec3{sx * 0.32, -0.01, -0.215}, mspbVec3{0.05, 0.048, 0.036})
	}

	// Place spellbook on the sloped lectern desk.
	bookXF := mspbXform{Pos: deskXF.point(mspbVec3{0, 0.002, -0.01}), RotX: deskTilt}
	if opts.open {
		b.addOpenBook(bookXF, 0.24, 0.062, 0.34, 0.18, opts.glow, rng)
	} else {
		b.addClosedBook(bookXF, 0.28, 0.085, 0.36, true, true, true, opts.glow, rng)
	}
}

func mspbBuildClosed(b *mspbBuilder, opts mspbOptions, rng *mspbRNG) {
	if opts.open {
		b.addOpenBook(mspbXform{}, 0.26, 0.068, 0.36, 0.12, opts.glow, rng)
		return
	}
	b.addClosedBook(mspbXform{}, 0.30, 0.095, 0.40, true, true, true, opts.glow, rng)
}

func mspbBuildFloating(b *mspbBuilder, opts mspbOptions, rng *mspbRNG) {
	// Carved stone & brass rune pedestal grounded at Y=0.
	b.wood.addCylinder(mspbXform{}, mspbVec3{0, 0.045, 0}, 0.36, 0.32, 0.09, 8)
	b.wood.addCylinder(mspbXform{}, mspbVec3{0, 0.13, 0}, 0.27, 0.24, 0.08, 8)
	b.brass.addTorus(mspbXform{}, mspbVec3{0, 0.172, 0}, 0.22, 0.012, 24, 6)

	// 4 small brass corner rune pillars around the pedestal rim.
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		px, pz := 0.27*math.Cos(a), 0.27*math.Sin(a)
		b.wood.addBox(mspbXform{RotY: a}, mspbVec3{px, 0.16, pz}, mspbVec3{0.055, 0.20, 0.055})
		b.brass.addOctaGem(mspbXform{}, mspbVec3{px, 0.28, pz}, 0.025, 0.035, 0.025)
	}

	// Grounded glowing rune ring on top of pedestal.
	if opts.glow {
		b.arcane.addTorus(mspbXform{}, mspbVec3{0, 0.185, 0}, 0.18, 0.009, 24, 6)
		b.addArcaneSigil(mspbXform{}, mspbVec3{0, 0.36, 0}, 0.16, rng)
	}

	// Levitating spellbook suspended above pedestal, tilted dramatically toward viewer.
	bookXF := mspbXform{
		Pos:  mspbVec3{0, 0.62, 0},
		RotX: 0.34,
		RotY: rng.rangeF(-0.08, 0.08),
		RotZ: rng.rangeF(-0.04, 0.04),
	}
	if opts.open {
		b.addOpenBook(bookXF, 0.25, 0.062, 0.35, 0.65, opts.glow, rng)
	} else {
		b.addClosedBook(bookXF, 0.28, 0.088, 0.38, true, true, true, opts.glow, rng)
	}
}

func mspbBuildChained(b *mspbBuilder, opts mspbOptions, rng *mspbRNG) {
	w, h, d := 0.32, 0.105, 0.42
	if opts.open {
		b.addOpenBook(mspbXform{}, 0.26, 0.068, 0.38, 0.35, opts.glow, rng)
		// Draped broken chain segments spilling off left and right covers.
		b.addChainStrand(mspbXform{}, mspbVec3{-0.24, 0.09, 0.14}, mspbVec3{-0.38, 0.02, 0.24}, 7, 0.018, 0.0055)
		b.addChainStrand(mspbXform{}, mspbVec3{0.24, 0.09, 0.14}, mspbVec3{0.38, 0.02, 0.24}, 7, 0.018, 0.0055)
		return
	}

	b.addClosedBook(mspbXform{}, w, h, d, true, true, false, opts.glow, rng)

	// Forged steel chains wrapped in an X across the top cover and down the sides.
	yTop := h + 0.018
	b.addChainStrand(mspbXform{}, mspbVec3{-w * 0.48, yTop, -d * 0.42}, mspbVec3{w * 0.48, yTop, d * 0.42}, 14, 0.018, 0.0055)
	b.addChainStrand(mspbXform{}, mspbVec3{-w * 0.48, yTop, d * 0.42}, mspbVec3{w * 0.48, yTop, -d * 0.42}, 14, 0.018, 0.0055)
	// Vertical wrap bands down spine (-X) and fore-edge (+X).
	for _, sz := range []float64{-0.42, 0.42} {
		b.addChainStrand(mspbXform{}, mspbVec3{-w*0.5 - 0.014, 0.015, sz * d}, mspbVec3{-w*0.5 - 0.014, yTop, sz * d}, 4, 0.017, 0.005)
		b.addChainStrand(mspbXform{}, mspbVec3{w*0.5 + 0.014, 0.015, sz * d}, mspbVec3{w*0.5 + 0.014, yTop, sz * d}, 4, 0.017, 0.005)
	}

	// Heavy forged iron padlock secured at the front fore-edge center.
	lockXF := mspbXform{Pos: mspbVec3{w*0.5 + 0.036, h * 0.46, 0}}
	b.brass.addBox(lockXF, mspbVec3{0, -0.012, 0}, mspbVec3{0.032, 0.058, 0.052})
	b.brass.addTorus(mspbXform{Pos: lockXF.Pos.add(mspbVec3{0, 0.024, 0}), RotY: math.Pi * 0.5}, mspbVec3{}, 0.020, 0.006, 12, 5)
	// Extra chain tail pooling beside the padlock.
	b.addChainStrand(mspbXform{}, mspbVec3{w*0.5 + 0.03, 0.02, 0.03}, mspbVec3{w*0.5 + 0.14, 0.014, 0.15}, 6, 0.017, 0.005)
}

func mspbBuildStack(b *mspbBuilder, opts mspbOptions, rng *mspbRNG) {
	// Asymmetric stack of 4 ancient spellbooks.
	specs := []struct {
		w, h, d float64
		yaw     float64
		dx, dz  float64
	}{
		{0.34, 0.088, 0.44, rng.rangeF(-0.06, 0.06), 0.0, 0.0},
		{0.31, 0.080, 0.40, 0.24 + rng.rangeF(-0.08, 0.08), 0.012, -0.01},
		{0.28, 0.074, 0.37, -0.18 + rng.rangeF(-0.08, 0.08), -0.01, 0.012},
		{0.26, 0.068, 0.34, 0.10 + rng.rangeF(-0.06, 0.06), 0.006, -0.006},
	}

	curY := 0.0
	for i, sp := range specs {
		xf := mspbXform{Pos: mspbVec3{sp.dx, curY, sp.dz}, RotY: sp.yaw}
		isTop := i == len(specs)-1
		if isTop && opts.open {
			b.addOpenBook(xf, sp.w*0.78, sp.h*0.85, sp.d, 0.16, opts.glow, rng)
		} else {
			b.addClosedBook(xf, sp.w, sp.h, sp.d, isTop, true, i == 0, opts.glow && isTop, rng)
		}
		curY += sp.h + 0.002
	}

	// If top book is closed, place quill inkpot and wax seal on top of the stack;
	// if open, place them neatly on the lower corner beside the open book.
	inkPos := mspbVec3{0.075, curY, -0.07}
	sealPos := mspbVec3{-0.065, curY, 0.09}
	if opts.open {
		inkPos = mspbVec3{0.24, 0.0, 0.16}
		sealPos = mspbVec3{-0.22, 0.0, 0.18}
	}

	// Inkpot: brass base, faceted crystal/ink bottle, brass neck collar.
	b.brass.addCylinder(mspbXform{}, inkPos.add(mspbVec3{0, 0.008, 0}), 0.036, 0.032, 0.016, 10)
	b.arcane.addCylinder(mspbXform{}, inkPos.add(mspbVec3{0, 0.036, 0}), 0.030, 0.022, 0.044, 10)
	b.brass.addCylinder(mspbXform{}, inkPos.add(mspbVec3{0, 0.064, 0}), 0.018, 0.020, 0.016, 10)

	// Feather quill sticking diagonally out of the inkpot.
	quillXF := mspbXform{Pos: inkPos.add(mspbVec3{0, 0.062, 0}), RotX: -0.32, RotZ: -0.28}
	b.wood.addCylinder(quillXF, mspbVec3{0, 0.11, 0}, 0.003, 0.0018, 0.22, 6)
	b.parchment.addBox(quillXF, mspbVec3{0.012, 0.16, 0}, mspbVec3{0.026, 0.11, 0.003})
	b.parchment.addBox(quillXF, mspbVec3{-0.008, 0.165, 0}, mspbVec3{0.016, 0.10, 0.003})

	// Stamped wax seal medallion.
	b.ribbon.addCylinder(mspbXform{}, sealPos.add(mspbVec3{0, 0.006, 0}), 0.032, 0.028, 0.012, 12)
	b.ribbon.addTorus(mspbXform{}, sealPos.add(mspbVec3{0, 0.012, 0}), 0.024, 0.004, 12, 5)
}

func mspbBuildAltar(b *mspbBuilder, opts mspbOptions, rng *mspbRNG) {
	// Carved stone altar table grounded at Y=0.
	tableW, tableH, tableD := 1.18, 0.78, 0.62
	slabH := 0.09
	baseH := 0.08

	// Bottom plinth slab.
	b.wood.addBox(mspbXform{}, mspbVec3{0, baseH * 0.5, 0}, mspbVec3{tableW * 0.96, baseH, tableD * 0.94})
	// Top molded altar slab.
	b.wood.addBox(mspbXform{}, mspbVec3{0, tableH - slabH*0.5, 0}, mspbVec3{tableW, slabH, tableD})
	b.wood.addBox(mspbXform{}, mspbVec3{0, tableH - slabH - 0.02, 0}, mspbVec3{tableW * 0.92, 0.04, tableD * 0.88})

	// 4 carved stone corner pillars + central relief panel.
	legH := tableH - slabH - baseH
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.wood.addBox(mspbXform{}, mspbVec3{sx * (tableW*0.5 - 0.12), baseH + legH*0.5, sz * (tableD*0.5 - 0.10)}, mspbVec3{0.13, legH, 0.13})
		}
	}
	b.wood.addBox(mspbXform{}, mspbVec3{0, baseH + legH*0.5, 0}, mspbVec3{tableW * 0.62, legH * 0.92, tableD * 0.54})

	// Ceremonial draped altar cloth hanging over front (+Z) and back (-Z).
	clothW := 0.56
	b.ribbon.addBox(mspbXform{}, mspbVec3{0, tableH + 0.005, 0}, mspbVec3{clothW, 0.01, tableD + 0.02})
	b.ribbon.addBox(mspbXform{}, mspbVec3{0, tableH - 0.24, tableD*0.5 + 0.012}, mspbVec3{clothW, 0.48, 0.014})
	b.ribbon.addBox(mspbXform{}, mspbVec3{0, tableH - 0.24, -tableD*0.5 - 0.012}, mspbVec3{clothW, 0.48, 0.014})
	// Gold brass trim hem on altar drape.
	b.brass.addBox(mspbXform{}, mspbVec3{0, tableH - 0.46, tableD*0.5 + 0.016}, mspbVec3{clothW, 0.025, 0.016})
	b.brass.addBox(mspbXform{}, mspbVec3{0, tableH - 0.46, -tableD*0.5 - 0.016}, mspbVec3{clothW, 0.025, 0.016})

	// Central ritual grimoire on the altar.
	bookXF := mspbXform{Pos: mspbVec3{0, tableH + 0.012, 0}}
	if opts.open {
		b.addOpenBook(bookXF, 0.24, 0.062, 0.34, 0.25, opts.glow, rng)
	} else {
		b.addClosedBook(bookXF, 0.28, 0.088, 0.38, true, true, true, opts.glow, rng)
	}

	// Two flanking brass candlesticks with wax candles and glowing flames.
	for _, sx := range []float64{-1, 1} {
		cx := sx * 0.44
		cz := -0.08
		base := mspbVec3{cx, tableH, cz}
		b.brass.addCylinder(mspbXform{}, base.add(mspbVec3{0, 0.015, 0}), 0.068, 0.042, 0.03, 12)
		b.brass.addCylinder(mspbXform{}, base.add(mspbVec3{0, 0.10, 0}), 0.018, 0.014, 0.14, 10)
		b.brass.addTorus(mspbXform{}, base.add(mspbVec3{0, 0.09, 0}), 0.024, 0.008, 12, 5)
		b.brass.addCylinder(mspbXform{}, base.add(mspbVec3{0, 0.18, 0}), 0.024, 0.042, 0.024, 12)
		// Wax candle body.
		candleH := 0.13 + rng.rangeF(-0.015, 0.015)
		b.parchment.addCylinder(mspbXform{}, base.add(mspbVec3{0, 0.192 + candleH*0.5, 0}), 0.020, 0.019, candleH, 10)
		// Flame (glowing arcane material when -lit=true, else small brass wick).
		if opts.glow {
			b.arcane.addOctaGem(mspbXform{}, base.add(mspbVec3{0, 0.192 + candleH + 0.028, 0}), 0.014, 0.032, 0.014)
		} else {
			b.brass.addCylinder(mspbXform{}, base.add(mspbVec3{0, 0.192 + candleH + 0.008, 0}), 0.003, 0.002, 0.016, 6)
		}
	}
}

func mspbPalette(color, preset string, glow bool) (leatherRGB, brassRGB, ribbonRGB, arcaneRGB, woodRGB [3]float32, brassMetal, brassRough float32) {
	switch color {
	case "indigo":
		leatherRGB = [3]float32{0.12, 0.16, 0.36}
		arcaneRGB = [3]float32{0.32, 0.72, 1.00}
		ribbonRGB = [3]float32{0.78, 0.60, 0.22}
	case "emerald":
		leatherRGB = [3]float32{0.10, 0.28, 0.18}
		arcaneRGB = [3]float32{0.25, 0.96, 0.60}
		ribbonRGB = [3]float32{0.76, 0.58, 0.20}
	case "obsidian":
		leatherRGB = [3]float32{0.11, 0.10, 0.13}
		arcaneRGB = [3]float32{0.76, 0.36, 1.00}
		ribbonRGB = [3]float32{0.54, 0.12, 0.20}
	case "leather":
		leatherRGB = [3]float32{0.38, 0.22, 0.12}
		arcaneRGB = [3]float32{1.00, 0.76, 0.28}
		ribbonRGB = [3]float32{0.64, 0.14, 0.16}
	default: // crimson
		leatherRGB = [3]float32{0.44, 0.10, 0.12}
		arcaneRGB = [3]float32{1.00, 0.56, 0.22}
		ribbonRGB = [3]float32{0.78, 0.58, 0.20}
	}

	// Burnished brass by default; forged steel/iron for chained forbidden tome.
	brassRGB = [3]float32{0.78, 0.61, 0.26}
	brassMetal = 0.88
	brassRough = 0.28
	if preset == "chained" {
		brassRGB = [3]float32{0.34, 0.36, 0.40}
		brassMetal = 0.85
		brassRough = 0.36
	}

	// Carved oak for lectern/stack; dark carved stone for floating pedestal and altar.
	woodRGB = [3]float32{0.35, 0.22, 0.13}
	if preset == "floating" || preset == "altar" {
		woodRGB = [3]float32{0.32, 0.31, 0.35}
	}

	if !glow {
		arcaneRGB = [3]float32{arcaneRGB[0] * 0.45, arcaneRGB[1] * 0.45, arcaneRGB[2] * 0.45}
	}
	return
}

func mspbBuild(opts mspbOptions) (*scenemodel.Built, mspbReport, error) {
	rng := mspbNewRNG(opts.seed)
	var b mspbBuilder

	switch opts.preset {
	case "lectern":
		mspbBuildLectern(&b, opts, rng)
	case "closed":
		mspbBuildClosed(&b, opts, rng)
	case "floating":
		mspbBuildFloating(&b, opts, rng)
	case "chained":
		mspbBuildChained(&b, opts, rng)
	case "stack":
		mspbBuildStack(&b, opts, rng)
	case "altar":
		mspbBuildAltar(&b, opts, rng)
	default:
		return nil, mspbReport{}, fmt.Errorf("gen mesh book: unknown style %q", opts.preset)
	}

	subs := []*mspbSubmesh{&b.leather, &b.parchment, &b.brass, &b.ribbon, &b.arcane, &b.wood}

	// Ground cleanly on Y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, s := range subs {
		for _, v := range s.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	scale32 := float32(opts.scale)
	minY32 := float32(minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].X *= scale32
			s.positions[i].Y = (s.positions[i].Y - minY32) * scale32
			s.positions[i].Z *= scale32
		}
	}

	leatherRGB, brassRGB, ribbonRGB, arcaneRGB, woodRGB, brassMetal, brassRough := mspbPalette(opts.color, opts.preset, opts.glow)

	arcaneEmissive := math3d.Vec3{}
	if opts.glow {
		arcaneEmissive = math3d.Vec3{
			X: arcaneRGB[0] * 1.65,
			Y: arcaneRGB[1] * 1.65,
			Z: arcaneRGB[2] * 1.65,
		}
	}

	type mspbSpec struct {
		sub *mspbSubmesh
		mat scenemodel.Material
	}
	specs := []mspbSpec{
		{
			sub: &b.leather,
			mat: scenemodel.Material{
				Name:      "spellbook_leather",
				BaseColor: math3d.Vec4{X: leatherRGB[0], Y: leatherRGB[1], Z: leatherRGB[2], W: 1},
				Roughness: 0.62,
				Metallic:  0.04,
			},
		},
		{
			sub: &b.parchment,
			mat: scenemodel.Material{
				Name:      "spellbook_parchment",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.87, Z: 0.76, W: 1},
				Roughness: 0.82,
				Metallic:  0.0,
			},
		},
		{
			sub: &b.brass,
			mat: scenemodel.Material{
				Name:      "spellbook_brass",
				BaseColor: math3d.Vec4{X: brassRGB[0], Y: brassRGB[1], Z: brassRGB[2], W: 1},
				Roughness: brassRough,
				Metallic:  brassMetal,
			},
		},
		{
			sub: &b.ribbon,
			mat: scenemodel.Material{
				Name:      "spellbook_ribbon",
				BaseColor: math3d.Vec4{X: ribbonRGB[0], Y: ribbonRGB[1], Z: ribbonRGB[2], W: 1},
				Roughness: 0.55,
				Metallic:  0.05,
			},
		},
		{
			sub: &b.arcane,
			mat: scenemodel.Material{
				Name:      "spellbook_arcane",
				BaseColor: math3d.Vec4{X: arcaneRGB[0], Y: arcaneRGB[1], Z: arcaneRGB[2], W: 1},
				Emissive:  arcaneEmissive,
				Roughness: 0.16,
				Metallic:  0.10,
			},
		},
		{
			sub: &b.wood,
			mat: scenemodel.Material{
				Name:      "spellbook_wood",
				BaseColor: math3d.Vec4{X: woodRGB[0], Y: woodRGB[1], Z: woodRGB[2], W: 1},
				Roughness: 0.68,
				Metallic:  0.02,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("spellbook")
	if err := root.AddChild(node); err != nil {
		return nil, mspbReport{}, fmt.Errorf("gen mesh book: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"spellbook": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "spellbook",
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

	rep := mspbReport{
		Preset:    opts.preset,
		Scale:     opts.scale,
		Open:      opts.open,
		Glow:      opts.glow,
		Color:     opts.color,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mspbCleanVec3(bMin),
		BoundsMax: mspbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mspbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}
