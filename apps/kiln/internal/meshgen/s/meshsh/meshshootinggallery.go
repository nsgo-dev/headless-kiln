package meshsh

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
	msglStyleCarnival = "carnival"
	msglStyleWestern  = "western"
	msglStyleTactical = "tactical"

	msglDefaultStyle   = msglStyleCarnival
	msglDefaultWidth   = 3.8
	msglDefaultDepth   = 2.6
	msglDefaultHeight  = 2.9
	msglDefaultLit     = true
	msglDefaultRifles  = 2
	msglDefaultTargets = 6
	msglDefaultSeed    = int64(1)

	msglMinWidth   = 1.5
	msglMaxWidth   = 12.0
	msglMinDepth   = 1.2
	msglMaxDepth   = 10.0
	msglMinHeight  = 1.8
	msglMaxHeight  = 6.0
	msglMinRifles  = 0
	msglMaxRifles  = 6
	msglMinTargets = 2
	msglMaxTargets = 16
)

var MeshshootinggalleryCommand = &clikit.Command{
	Name:    "meshshootinggallery",
	Summary: "Generate procedural carnival midway shooting-gallery booth, Wild-West target range, and tactical indoor firing-lane GLBs",
	Define:  msglDefine,
}

type msglOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Lit     bool
	Rifles  int
	Targets int
	Seed    int64
}

type msglReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	Rifles      int        `json:"rifles"`
	Targets     int        `json:"targets"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"has_emissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"bounds_min"`
	BoundsMax   [3]float64 `json:"bounds_max"`
}

type msglResult struct {
	clikit.Result
	msglReport
}

type msglSlot int

const (
	msglSlotRedWood msglSlot = iota
	msglSlotCreamWood
	msglSlotGoldTrim
	msglSlotTimber
	msglSlotDarkWood
	msglSlotTargetYellow
	msglSlotBullseyeRed
	msglSlotBullseyeWhite
	msglSlotGunmetal
	msglSlotBrushedSteel
	msglSlotGlassGreen
	msglSlotHay
	msglSlotPlushPink
	msglSlotPlushBlue
	msglSlotPadding
	msglSlotEmissive
	msglSlotCount
)

func msglDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		rifles  int
		targets int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msglDefaultStyle, "shooting gallery `style`: carnival, western, or tactical")
	fs.Float64Var(&width, "width", msglDefaultWidth, "overall gallery `width` in meters (1.5..12.0)")
	fs.Float64Var(&depth, "depth", msglDefaultDepth, "overall gallery `depth` in meters (1.2..10.0)")
	fs.Float64Var(&height, "height", msglDefaultHeight, "overall gallery `height` in meters (1.8..6.0)")
	fs.BoolVar(&lit, "lit", msglDefaultLit, "enable emissive marquee bulbs, lanterns, and range spotlights")
	fs.IntVar(&rifles, "rifles", msglDefaultRifles, "number of gallery `rifles` or shooting bench stations (0..6)")
	fs.IntVar(&targets, "targets", msglDefaultTargets, "number of `targets` per track or rail (2..16)")
	fs.Int64Var(&seed, "seed", msglDefaultSeed, "deterministic PRNG `seed` for target and prop placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh shootinggallery takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh shootinggallery needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case msglStyleCarnival, msglStyleWestern, msglStyleTactical:
		default:
			return clikit.Usagef("-style must be carnival, western, or tactical, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < msglMinWidth || width > msglMaxWidth {
			return clikit.Usagef("-width must be finite in [%.1f, %.1f], got %v", msglMinWidth, msglMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < msglMinDepth || depth > msglMaxDepth {
			return clikit.Usagef("-depth must be finite in [%.1f, %.1f], got %v", msglMinDepth, msglMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < msglMinHeight || height > msglMaxHeight {
			return clikit.Usagef("-height must be finite in [%.1f, %.1f], got %v", msglMinHeight, msglMaxHeight, height)
		}
		if rifles < msglMinRifles || rifles > msglMaxRifles {
			return clikit.Usagef("-rifles must be in [%d, %d], got %d", msglMinRifles, msglMaxRifles, rifles)
		}
		if targets < msglMinTargets || targets > msglMaxTargets {
			return clikit.Usagef("-targets must be in [%d, %d], got %d", msglMinTargets, msglMaxTargets, targets)
		}

		opts := msglOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Lit:     lit,
			Rifles:  rifles,
			Targets: targets,
			Seed:    seed,
		}

		rep, err := msglWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msglResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshshootinggallery"},
			msglReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, lit=%t, rifles=%d, targets=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Rifles, rep.Targets, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// msglRNG is a deterministic splitmix64 PRNG.
type msglRNG struct {
	state uint64
}

func msglNewRNG(seed int64) *msglRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &msglRNG{state: s}
}

func (r *msglRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msglRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *msglRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// msglVec3 is a 64-bit 3D vector for procedural geometry construction.
type msglVec3 struct {
	x, y, z float64
}

func msglAdd(a, b msglVec3) msglVec3            { return msglVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func msglSub(a, b msglVec3) msglVec3            { return msglVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func msglScaleV(a msglVec3, s float64) msglVec3 { return msglVec3{a.x * s, a.y * s, a.z * s} }
func msglDot(a, b msglVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func msglCross(a, b msglVec3) msglVec3 {
	return msglVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func msglLen(a msglVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func msglUnit(a msglVec3) msglVec3 {
	l := msglLen(a)
	if l < 1e-12 {
		return msglVec3{0, 1, 0}
	}
	return msglVec3{a.x / l, a.y / l, a.z / l}
}

// msglXform is a rigid local-to-world transform.
type msglXform struct {
	origin msglVec3
	right  msglVec3
	up     msglVec3
	fwd    msglVec3
}

func msglIdentity() msglXform {
	return msglXform{
		right: msglVec3{1, 0, 0},
		up:    msglVec3{0, 1, 0},
		fwd:   msglVec3{0, 0, 1},
	}
}

func msglTranslate(x, y, z float64) msglXform {
	xf := msglIdentity()
	xf.origin = msglVec3{x, y, z}
	return xf
}

func msglRotateX(rad float64) msglXform {
	c, s := math.Cos(rad), math.Sin(rad)
	return msglXform{
		right: msglVec3{1, 0, 0},
		up:    msglVec3{0, c, s},
		fwd:   msglVec3{0, -s, c},
	}
}

func msglRotateY(rad float64) msglXform {
	c, s := math.Cos(rad), math.Sin(rad)
	return msglXform{
		right: msglVec3{c, 0, -s},
		up:    msglVec3{0, 1, 0},
		fwd:   msglVec3{s, 0, c},
	}
}

func msglRotateZ(rad float64) msglXform {
	c, s := math.Cos(rad), math.Sin(rad)
	return msglXform{
		right: msglVec3{c, s, 0},
		up:    msglVec3{-s, c, 0},
		fwd:   msglVec3{0, 0, 1},
	}
}

func (xf msglXform) point(p msglVec3) msglVec3 {
	return msglVec3{
		x: xf.origin.x + xf.right.x*p.x + xf.up.x*p.y + xf.fwd.x*p.z,
		y: xf.origin.y + xf.right.y*p.x + xf.up.y*p.y + xf.fwd.y*p.z,
		z: xf.origin.z + xf.right.z*p.x + xf.up.z*p.y + xf.fwd.z*p.z,
	}
}

func (xf msglXform) dir(d msglVec3) msglVec3 {
	return msglUnit(msglVec3{
		x: xf.right.x*d.x + xf.up.x*d.y + xf.fwd.x*d.z,
		y: xf.right.y*d.x + xf.up.y*d.y + xf.fwd.y*d.z,
		z: xf.right.z*d.x + xf.up.z*d.y + xf.fwd.z*d.z,
	})
}

func (xf msglXform) compose(child msglXform) msglXform {
	return msglXform{
		origin: xf.point(child.origin),
		right:  xf.dir(child.right),
		up:     xf.dir(child.up),
		fwd:    xf.dir(child.fwd),
	}
}

// msglSubmesh accumulates indexed triangles for a single PBR material slot.
type msglSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msglSubmesh) addVertex(p, n msglVec3, u, v float64) uint32 {
	n = msglUnit(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msglSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msglSubmesh) addFlatQuad(a, b, c, d msglVec3, u0, v0, u1, v1 float64) {
	n := msglUnit(msglCross(msglSub(b, a), msglSub(c, a)))
	va := m.addVertex(a, n, u0, v0)
	vb := m.addVertex(b, n, u1, v0)
	vc := m.addVertex(c, n, u1, v1)
	vd := m.addVertex(d, n, u0, v1)
	m.addTri(va, vb, vc)
	m.addTri(va, vc, vd)
}

func (m *msglSubmesh) addBox(xf msglXform, center msglVec3, hx, hy, hz float64) {
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	p := func(sx, sy, sz float64) msglVec3 {
		return xf.point(msglVec3{center.x + sx*hx, center.y + sy*hy, center.z + sz*hz})
	}
	// +Z front
	m.addFlatQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), 0, 0, 1, 1)
	// -Z back
	m.addFlatQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), 0, 0, 1, 1)
	// +X right
	m.addFlatQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), 0, 0, 1, 1)
	// -X left
	m.addFlatQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), 0, 0, 1, 1)
	// +Y top
	m.addFlatQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), 0, 0, 1, 1)
	// -Y bottom
	m.addFlatQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), 0, 0, 1, 1)
}

func (m *msglSubmesh) addCylinder(xf msglXform, base msglVec3, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 || height <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	slope := (rBot - rTop) / height
	botIdx := make([]uint32, segs+1)
	topIdx := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		ln := msglUnit(msglVec3{ca, slope, sa})
		wn := xf.dir(ln)
		pb := xf.point(msglVec3{base.x + ca*rBot, base.y, base.z + sa*rBot})
		pt := xf.point(msglVec3{base.x + ca*rTop, base.y + height, base.z + sa*rTop})
		botIdx[i] = m.addVertex(pb, wn, u, 0)
		topIdx[i] = m.addVertex(pt, wn, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(botIdx[i], topIdx[i], topIdx[i+1])
		m.addTri(botIdx[i], topIdx[i+1], botIdx[i+1])
	}
	if capTop && rTop > 1e-6 {
		wn := xf.dir(msglVec3{0, 1, 0})
		cIdx := m.addVertex(xf.point(msglVec3{base.x, base.y + height, base.z}), wn, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := xf.point(msglVec3{base.x + ca*rTop, base.y + height, base.z + sa*rTop})
			ring[i] = m.addVertex(pt, wn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[i+1], ring[i])
		}
	}
	if capBot && rBot > 1e-6 {
		wn := xf.dir(msglVec3{0, -1, 0})
		cIdx := m.addVertex(xf.point(base), wn, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pb := xf.point(msglVec3{base.x + ca*rBot, base.y, base.z + sa*rBot})
			ring[i] = m.addVertex(pb, wn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[i], ring[i+1])
		}
	}
}

func (m *msglSubmesh) addSphere(xf msglXform, center msglVec3, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 4 || rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			lx, ly, lz := sp*ct, cp, sp*st
			lp := msglVec3{center.x + lx*rx, center.y + ly*ry, center.z + lz*rz}
			ln := msglUnit(msglVec3{lx / rx, ly / ry, lz / rz})
			row[s] = m.addVertex(xf.point(lp), xf.dir(ln), u, v)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r+1][s]
			c := grid[r+1][s+1]
			d := grid[r][s+1]
			if r > 0 {
				m.addTri(a, c, b)
			}
			if r < rings-1 {
				m.addTri(a, d, c)
			}
		}
	}
}

func (m *msglSubmesh) addTube(p0, p1 msglVec3, r0, r1 float64, segs int) {
	delta := msglSub(p1, p0)
	length := msglLen(delta)
	if length <= 1e-6 {
		return
	}
	up := msglScaleV(delta, 1.0/length)
	ref := msglVec3{0, 1, 0}
	if math.Abs(msglDot(up, ref)) > 0.95 {
		ref = msglVec3{1, 0, 0}
	}
	right := msglUnit(msglCross(ref, up))
	fwd := msglUnit(msglCross(up, right))
	xf := msglXform{origin: p0, right: right, up: up, fwd: fwd}
	m.addCylinder(xf, msglVec3{}, r0, r1, length, segs, true, true)
}

func (m *msglSubmesh) addTorus(xf msglXform, center msglVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		a := u * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			b := v * 2.0 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			r := majorR + minorR*cb
			lp := msglVec3{center.x + r*ca, center.y + minorR*sb, center.z + r*sa}
			ln := msglVec3{ca * cb, sb, sa * cb}
			row[j] = m.addVertex(xf.point(lp), xf.dir(ln), u, v)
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

// addDiscZ adds a circular disc whose flat faces point along +/-Z in xf's local frame.
func (m *msglSubmesh) addDiscZ(xf msglXform, center msglVec3, radius, thickness float64, segs int) {
	rot := xf.compose(msglTranslate(center.x, center.y, center.z-thickness*0.5)).compose(msglRotateX(math.Pi * 0.5))
	m.addCylinder(rot, msglVec3{}, radius, radius, thickness, segs, true, true)
}

type msglBuilder struct {
	slots [msglSlotCount]*msglSubmesh
	rng   *msglRNG
}

func msglNewBuilder(seed int64) *msglBuilder {
	b := &msglBuilder{rng: msglNewRNG(seed)}
	for i := range b.slots {
		b.slots[i] = &msglSubmesh{}
	}
	return b
}

func (b *msglBuilder) s(slot msglSlot) *msglSubmesh {
	return b.slots[slot]
}

// msglAddGalleryRifle builds a detailed cork/BB or lever-action gallery rifle oriented along local -Z.
func (b *msglBuilder) addGalleryRifle(xf msglXform, western bool) {
	wood := b.s(msglSlotDarkWood)
	metal := b.s(msglSlotGunmetal)
	trim := b.s(msglSlotGoldTrim)

	// Buttstock (+Z rear)
	wood.addBox(xf, msglVec3{0, -0.015, 0.24}, 0.022, 0.055, 0.14)
	// Grip neck
	wood.addBox(xf.compose(msglTranslate(0, 0.005, 0.08)).compose(msglRotateX(0.22)), msglVec3{}, 0.019, 0.026, 0.055)
	// Forestock
	wood.addBox(xf, msglVec3{0, -0.004, -0.14}, 0.021, 0.022, 0.13)
	// Receiver
	metal.addBox(xf, msglVec3{0, 0.012, -0.01}, 0.020, 0.026, 0.075)
	// Barrel (oriented along -Z)
	metal.addTube(xf.point(msglVec3{0, 0.020, -0.06}), xf.point(msglVec3{0, 0.020, -0.46}), 0.011, 0.009, 10)
	// Under-barrel magazine tube
	metal.addTube(xf.point(msglVec3{0, -0.001, -0.08}), xf.point(msglVec3{0, -0.001, -0.36}), 0.008, 0.008, 8)
	// Brass barrel bands & muzzle tip
	trim.addTube(xf.point(msglVec3{0, 0.010, -0.25}), xf.point(msglVec3{0, 0.010, -0.27}), 0.022, 0.022, 10)
	trim.addTube(xf.point(msglVec3{0, 0.020, -0.445}), xf.point(msglVec3{0, 0.020, -0.468}), 0.012, 0.012, 10)
	// Front & rear iron sights
	metal.addBox(xf, msglVec3{0, 0.036, -0.43}, 0.003, 0.010, 0.008)
	metal.addBox(xf, msglVec3{0, 0.038, -0.11}, 0.008, 0.008, 0.008)
	// Trigger guard or western lever loop
	guardZ := 0.025
	guardR := 0.024
	if western {
		guardZ = 0.045
		guardR = 0.034
	}
	metal.addTorus(xf.compose(msglTranslate(0, -0.022, guardZ)).compose(msglRotateZ(math.Pi*0.5)), msglVec3{}, guardR, 0.005, 10, 6)
}

// addChain adds a catenary chain of alternating torus links between p0 and p1.
func (b *msglBuilder) addChain(p0, p1 msglVec3, sag float64, links int, slot msglSlot) {
	if links < 3 {
		links = 3
	}
	sub := b.s(slot)
	for i := 0; i < links; i++ {
		t0 := float64(i) / float64(links)
		t1 := float64(i+1) / float64(links)
		tm := 0.5 * (t0 + t1)
		pos := func(t float64) msglVec3 {
			p := msglAdd(msglScaleV(p0, 1-t), msglScaleV(p1, t))
			p.y -= 4.0 * sag * t * (1 - t)
			return p
		}
		a := pos(t0)
		c := pos(t1)
		mid := pos(tm)
		dir := msglUnit(msglSub(c, a))
		ref := msglVec3{0, 1, 0}
		if math.Abs(msglDot(dir, ref)) > 0.92 {
			ref = msglVec3{1, 0, 0}
		}
		right := msglUnit(msglCross(ref, dir))
		fwd := msglUnit(msglCross(dir, right))
		xf := msglXform{origin: mid, right: right, up: dir, fwd: fwd}
		if i%2 == 1 {
			xf = xf.compose(msglRotateY(math.Pi * 0.5))
		}
		sub.addTorus(xf.compose(msglRotateX(math.Pi*0.5)), msglVec3{}, 0.011, 0.0032, 8, 5)
	}
}

// addDuckTarget builds a carnival tin-duck silhouette mounted on a hinged paddle.
func (b *msglBuilder) addDuckTarget(xf msglXform, scale float64) {
	duck := b.s(msglSlotTargetYellow)
	beak := b.s(msglSlotGoldTrim)
	hinge := b.s(msglSlotGunmetal)
	eye := b.s(msglSlotBullseyeRed)

	// Hinged steel base clip
	hinge.addBox(xf, msglVec3{0, 0.015 * scale, 0}, 0.045*scale, 0.015*scale, 0.020*scale)
	// Duck body (oval silhouette plate)
	duck.addSphere(xf, msglVec3{0, 0.095 * scale, 0}, 0.095*scale, 0.058*scale, 0.014*scale, 6, 12)
	// Upturned tail fin
	duck.addBox(xf.compose(msglTranslate(-0.088*scale, 0.135*scale, 0)).compose(msglRotateZ(-0.55)),
		msglVec3{}, 0.032*scale, 0.016*scale, 0.010*scale)
	// Arched neck
	duck.addBox(xf.compose(msglTranslate(0.068*scale, 0.165*scale, 0)).compose(msglRotateZ(-0.18)),
		msglVec3{}, 0.022*scale, 0.052*scale, 0.012*scale)
	// Head
	duck.addSphere(xf, msglVec3{0.082 * scale, 0.222 * scale, 0}, 0.036*scale, 0.032*scale, 0.013*scale, 5, 10)
	// Beak pointing +X
	beak.addBox(xf, msglVec3{0.128 * scale, 0.218 * scale, 0}, 0.026*scale, 0.009*scale, 0.008*scale)
	// Wing relief & bullseye center dot on flank
	beak.addSphere(xf, msglVec3{-0.005 * scale, 0.098 * scale, 0.012 * scale}, 0.046*scale, 0.028*scale, 0.006*scale, 4, 8)
	eye.addDiscZ(xf, msglVec3{0.005 * scale, 0.098 * scale, 0.017 * scale}, 0.022*scale, 0.005*scale, 10)
}

// addBullseyeDisc builds a concentric layered bullseye target facing +Z.
func (b *msglBuilder) addBullseyeDisc(xf msglXform, radius, thickness float64) {
	b.s(msglSlotBullseyeWhite).addDiscZ(xf, msglVec3{0, 0, 0}, radius, thickness, 16)
	b.s(msglSlotBullseyeRed).addDiscZ(xf, msglVec3{0, 0, thickness * 0.25}, radius*0.74, thickness*0.7, 16)
	b.s(msglSlotBullseyeWhite).addDiscZ(xf, msglVec3{0, 0, thickness * 0.45}, radius*0.48, thickness*0.5, 14)
	b.s(msglSlotBullseyeRed).addDiscZ(xf, msglVec3{0, 0, thickness * 0.62}, radius*0.24, thickness*0.4, 12)
	b.s(msglSlotTargetYellow).addDiscZ(xf, msglVec3{0, 0, thickness * 0.78}, radius*0.10, thickness*0.3, 10)
}

// addPlushPrize builds a stylized carnival plush bear prize.
func (b *msglBuilder) addPlushPrize(xf msglXform, scale float64, primary msglSlot) {
	body := b.s(primary)
	accent := b.s(msglSlotCreamWood)
	// Torso
	body.addSphere(xf, msglVec3{0, 0.11 * scale, 0}, 0.068*scale, 0.082*scale, 0.058*scale, 6, 10)
	// Belly patch
	accent.addSphere(xf, msglVec3{0, 0.105 * scale, 0.046 * scale}, 0.036*scale, 0.044*scale, 0.018*scale, 5, 8)
	// Head
	body.addSphere(xf, msglVec3{0, 0.23 * scale, 0}, 0.058*scale, 0.056*scale, 0.054*scale, 6, 10)
	// Snout
	accent.addSphere(xf, msglVec3{0, 0.22 * scale, 0.048 * scale}, 0.022*scale, 0.016*scale, 0.016*scale, 4, 8)
	// Ears
	body.addSphere(xf, msglVec3{-0.046 * scale, 0.278 * scale, 0}, 0.020*scale, 0.020*scale, 0.014*scale, 4, 8)
	body.addSphere(xf, msglVec3{0.046 * scale, 0.278 * scale, 0}, 0.020*scale, 0.020*scale, 0.014*scale, 4, 8)
	// Arms & legs
	body.addSphere(xf, msglVec3{-0.078 * scale, 0.13 * scale, 0.01 * scale}, 0.024*scale, 0.042*scale, 0.024*scale, 4, 8)
	body.addSphere(xf, msglVec3{0.078 * scale, 0.13 * scale, 0.01 * scale}, 0.024*scale, 0.042*scale, 0.024*scale, 4, 8)
	body.addSphere(xf, msglVec3{-0.038 * scale, 0.032 * scale, 0.032 * scale}, 0.028*scale, 0.028*scale, 0.040*scale, 4, 8)
	body.addSphere(xf, msglVec3{0.038 * scale, 0.032 * scale, 0.032 * scale}, 0.028*scale, 0.028*scale, 0.040*scale, 4, 8)
}

func msglBuildCarnival(b *msglBuilder, opts msglOptions) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	hw, hd := W*0.5, D*0.5
	id := msglIdentity()

	floorH := 0.08
	wallT := 0.08
	postW := 0.10
	counterH := math.Min(0.95, H*0.36)
	counterD := math.Min(0.54, D*0.24)
	marqueeY := H - 0.52
	marqueeH := 0.42

	// 1. Boardwalk timber floor deck.
	b.s(msglSlotTimber).addBox(id, msglVec3{0, floorH * 0.5, 0}, hw, floorH*0.5, hd)

	// 2. Back wall with dark interior panel & upper red/cream carnival stripes.
	backZ := -hd + wallT*0.5
	b.s(msglSlotDarkWood).addBox(id, msglVec3{0, floorH + (marqueeY-floorH)*0.5, backZ}, hw-wallT*0.5, (marqueeY-floorH)*0.5, wallT*0.5)
	stripeCount := int(math.Max(6, math.Round(W/0.35)))
	stripeW := (W - 2*wallT) / float64(stripeCount)
	for i := 0; i < stripeCount; i++ {
		sx := -hw + wallT + (float64(i)+0.5)*stripeW
		slot := msglSlotRedWood
		if i%2 == 1 {
			slot = msglSlotCreamWood
		}
		b.s(slot).addBox(id, msglVec3{sx, marqueeY - 0.14, backZ + wallT*0.55}, stripeW*0.49, 0.14, 0.018)
	}

	// 3. Corner posts & side booth walls (lower wainscoting + open upper frame).
	for _, side := range []float64{-1, 1} {
		x := side * (hw - postW*0.5)
		// Front & rear posts
		b.s(msglSlotCreamWood).addBox(id, msglVec3{x, floorH + (H-floorH)*0.5, hd - postW*0.5}, postW*0.5, (H-floorH)*0.5, postW*0.5)
		b.s(msglSlotCreamWood).addBox(id, msglVec3{x, floorH + (H-floorH)*0.5, -hd + postW*0.5}, postW*0.5, (H-floorH)*0.5, postW*0.5)
		// Gold post collars
		b.s(msglSlotGoldTrim).addBox(id, msglVec3{x, counterH + 0.04, hd - postW*0.5}, postW*0.62, 0.03, postW*0.62)
		b.s(msglSlotGoldTrim).addBox(id, msglVec3{x, marqueeY - 0.04, hd - postW*0.5}, postW*0.62, 0.03, postW*0.62)

		// Side wall lower wainscoting panels
		sidePanels := 4
		panelD := (D - 2*postW) / float64(sidePanels)
		for p := 0; p < sidePanels; p++ {
			pz := -hd + postW + (float64(p)+0.5)*panelD
			slot := msglSlotRedWood
			if p%2 == 1 {
				slot = msglSlotCreamWood
			}
			b.s(slot).addBox(id, msglVec3{side * (hw - wallT*0.5), floorH + (counterH-floorH)*0.5, pz}, wallT*0.45, (counterH-floorH)*0.5, panelD*0.49)
		}
		// Side wall upper rail & back half solid panel
		b.s(msglSlotRedWood).addBox(id, msglVec3{side * (hw - wallT*0.5), marqueeY - 0.05, 0}, wallT*0.5, 0.06, hd-postW)
		b.s(msglSlotDarkWood).addBox(id, msglVec3{side * (hw - wallT*0.5), counterH + (marqueeY-counterH)*0.5, -hd * 0.45}, wallT*0.45, (marqueeY-counterH)*0.5, hd*0.45)

		// Hanging plush-prize side shelves (two tiers per side)
		shelfW := 0.24
		shelfX := side * (hw - wallT - shelfW*0.5)
		for tier, sy := range []float64{counterH + 0.36, counterH + 0.86} {
			if sy > marqueeY-0.30 {
				continue
			}
			b.s(msglSlotCreamWood).addBox(id, msglVec3{shelfX, sy, -hd * 0.28}, shelfW*0.5, 0.02, hd*0.52)
			b.s(msglSlotGoldTrim).addBox(id, msglVec3{shelfX, sy - 0.04, -hd*0.28 - hd*0.35}, shelfW*0.45, 0.025, 0.02)
			b.s(msglSlotGoldTrim).addBox(id, msglVec3{shelfX, sy - 0.04, -hd*0.28 + hd*0.35}, shelfW*0.45, 0.025, 0.02)

			prizesOnShelf := 3
			for pi := 0; pi < prizesOnShelf; pi++ {
				pz := -hd*0.68 + float64(pi)*(hd*0.76/float64(prizesOnShelf-1))
				yaw := -side * (math.Pi*0.5 - 0.25 + b.rng.rangeF(-0.18, 0.18))
				pSlot := msglSlotPlushPink
				if (pi+tier)%2 == 1 {
					pSlot = msglSlotPlushBlue
				}
				if (pi+tier)%3 == 2 {
					pSlot = msglSlotTargetYellow
				}
				pxf := msglTranslate(shelfX, sy+0.02, pz).compose(msglRotateY(yaw))
				b.addPlushPrize(pxf, 0.88+b.rng.rangeF(-0.08, 0.10), pSlot)
			}
		}
	}

	// 4. Front shooting counter with striped fascia & brass trim.
	frontZ := hd - counterD*0.5
	frontStripes := int(math.Max(6, math.Round(W/0.34)))
	fStripeW := (W - 2*postW) / float64(frontStripes)
	for i := 0; i < frontStripes; i++ {
		fx := -hw + postW + (float64(i)+0.5)*fStripeW
		slot := msglSlotRedWood
		if i%2 == 1 {
			slot = msglSlotCreamWood
		}
		b.s(slot).addBox(id, msglVec3{fx, floorH + (counterH-floorH)*0.5, hd - 0.06}, fStripeW*0.49, (counterH-floorH)*0.5, 0.05)
	}
	// Counter slab + gold edge trim
	b.s(msglSlotTimber).addBox(id, msglVec3{0, counterH + 0.03, frontZ + 0.04}, hw-0.02, 0.035, counterD*0.5+0.05)
	b.s(msglSlotGoldTrim).addBox(id, msglVec3{0, counterH + 0.03, hd + 0.095}, hw-0.01, 0.022, 0.014)

	// 5. Chained cork/BB gallery rifles resting on the counter.
	if opts.Rifles > 0 {
		usableW := W - 0.9
		for i := 0; i < opts.Rifles; i++ {
			t := 0.5
			if opts.Rifles > 1 {
				t = float64(i) / float64(opts.Rifles-1)
			}
			rx := -usableW*0.5 + t*usableW + b.rng.rangeF(-0.05, 0.05)
			yaw := b.rng.rangeF(-0.22, 0.22)
			rxf := msglTranslate(rx, counterH+0.115, frontZ+0.02).compose(msglRotateY(yaw)).compose(msglRotateX(0.05))
			b.addGalleryRifle(rxf, false)

			// Counter brass anchor ring & catenary chain to rifle
			anchor := msglVec3{rx + 0.14, counterH + 0.075, frontZ + 0.12}
			b.s(msglSlotGoldTrim).addTorus(msglTranslate(anchor.x, anchor.y, anchor.z), msglVec3{}, 0.018, 0.005, 8, 5)
			swivel := rxf.point(msglVec3{0, -0.02, -0.02})
			b.addChain(anchor, swivel, 0.065, 9, msglSlotGoldTrim)
		}
	}

	// 6. Three tiered motorized target tracks with metal ducks & spinning bullseyes.
	trackW := W - 0.65
	tierHeights := [3]float64{counterH + 0.08, counterH + 0.50, counterH + 0.96}
	tierDepths := [3]float64{-hd + 0.68, -hd + 0.46, -hd + 0.24}

	for tier := 0; tier < 3; tier++ {
		ty := tierHeights[tier]
		tz := tierDepths[tier]
		if ty > marqueeY-0.32 {
			continue
		}
		// Tier wooden riser cabinet & steel conveyor track rail
		b.s(msglSlotDarkWood).addBox(id, msglVec3{0, floorH + (ty-floorH)*0.5, tz - 0.04}, trackW*0.5, (ty-floorH)*0.5, 0.09)
		b.s(msglSlotGunmetal).addBox(id, msglVec3{0, ty + 0.02, tz}, trackW*0.5, 0.025, 0.045)
		b.s(msglSlotBrushedSteel).addBox(id, msglVec3{0, ty + 0.048, tz}, trackW*0.5, 0.008, 0.020)

		// Wave-painted track valance fronting the conveyor
		valSlot := msglSlotPlushBlue
		if tier == 2 {
			valSlot = msglSlotRedWood
		}
		b.s(valSlot).addBox(id, msglVec3{0, ty - 0.03, tz + 0.055}, trackW*0.5, 0.065, 0.014)
		// Scalloped wave crests along the valance
		waveSegs := int(math.Max(6, math.Round(trackW/0.24)))
		waveStep := trackW / float64(waveSegs)
		for w := 0; w < waveSegs; w++ {
			wx := -trackW*0.5 + (float64(w)+0.5)*waveStep
			b.s(msglSlotCreamWood).addDiscZ(id, msglVec3{wx, ty + 0.035, tz + 0.058}, waveStep*0.42, 0.012, 10)
		}

		// Populate targets along the track
		for ti := 0; ti < opts.Targets; ti++ {
			u := (float64(ti) + 0.5) / float64(opts.Targets)
			tx := -trackW*0.46 + u*trackW*0.92 + b.rng.rangeF(-0.02, 0.02)
			if tier < 2 {
				// Yellow metal duck silhouettes; occasionally knock one back based on seed
				knocked := b.rng.float64() < 0.18
				dxf := msglTranslate(tx, ty+0.055, tz)
				if knocked {
					dxf = dxf.compose(msglRotateX(-1.15))
				}
				if tier == 1 {
					// Middle row marches right-to-left
					dxf = dxf.compose(msglRotateY(math.Pi))
				}
				b.addDuckTarget(dxf, 0.92)
			} else {
				// Top track: spinning concentric bullseye discs on vertical steel stems
				stemH := 0.11
				b.s(msglSlotGunmetal).addTube(msglVec3{tx, ty + 0.05, tz}, msglVec3{tx, ty + 0.05 + stemH, tz}, 0.008, 0.008, 8)
				spin := b.rng.rangeF(-0.22, 0.22)
				dxf := msglTranslate(tx, ty+0.05+stemH+0.085, tz).compose(msglRotateY(spin))
				b.addBullseyeDisc(dxf, 0.11, 0.018)
			}
		}
	}

	// 7. Upper rear prize rail with hanging plush prizes.
	railY := marqueeY - 0.20
	b.s(msglSlotGoldTrim).addTube(msglVec3{-hw + 0.25, railY, -hd + 0.20}, msglVec3{hw - 0.25, railY, -hd + 0.20}, 0.014, 0.014, 10)
	hangCount := int(math.Max(3, math.Min(7, math.Round(W/0.65))))
	for hi := 0; hi < hangCount; hi++ {
		u := (float64(hi) + 0.5) / float64(hangCount)
		hx := (-hw + 0.45) + u*(W-0.90)
		pSlot := msglSlotPlushPink
		if hi%2 == 1 {
			pSlot = msglSlotPlushBlue
		}
		b.s(msglSlotGunmetal).addTube(msglVec3{hx, railY, -hd + 0.20}, msglVec3{hx, railY - 0.10, -hd + 0.20}, 0.004, 0.004, 6)
		b.addPlushPrize(msglTranslate(hx, railY-0.36, -hd+0.20), 0.85, pSlot)
	}

	// 8. Striped roof, overhanging scalloped awning, marquee signboard & glowing bulbs.
	roofZ0, roofZ1 := -hd-0.06, hd+0.55
	roofDepth := roofZ1 - roofZ0
	awningStripes := int(math.Max(8, math.Round(W/0.32)))
	aStripeW := (W + 0.24) / float64(awningStripes)
	slopeRad := 0.14
	roofCenterZ := 0.5 * (roofZ0 + roofZ1)
	roofBaseY := H - 0.10

	for i := 0; i < awningStripes; i++ {
		ax := -(W+0.24)*0.5 + (float64(i)+0.5)*aStripeW
		slot := msglSlotRedWood
		if i%2 == 1 {
			slot = msglSlotCreamWood
		}
		rxf := msglTranslate(ax, roofBaseY, roofCenterZ).compose(msglRotateX(slopeRad))
		b.s(slot).addBox(rxf, msglVec3{}, aStripeW*0.495, 0.032, roofDepth*0.5)

		// Scalloped front awning valance drop
		frontDropY := roofBaseY - math.Sin(slopeRad)*(roofDepth*0.5) - 0.09
		b.s(slot).addBox(id, msglVec3{ax, frontDropY + 0.03, roofZ1 - 0.02}, aStripeW*0.49, 0.06, 0.015)
		b.s(slot).addDiscZ(id, msglVec3{ax, frontDropY - 0.02, roofZ1 - 0.02}, aStripeW*0.48, 0.024, 12)
	}

	// Raised carnival marquee header above front awning
	marqueeZ := hd + 0.02
	b.s(msglSlotRedWood).addBox(id, msglVec3{0, marqueeY + marqueeH*0.5, marqueeZ}, hw+0.04, marqueeH*0.5, 0.07)
	// Gold outer molding frame around marquee
	b.s(msglSlotGoldTrim).addBox(id, msglVec3{0, marqueeY + marqueeH + 0.025, marqueeZ + 0.01}, hw+0.08, 0.028, 0.09)
	b.s(msglSlotGoldTrim).addBox(id, msglVec3{0, marqueeY - 0.02, marqueeZ + 0.01}, hw+0.08, 0.025, 0.09)
	b.s(msglSlotGoldTrim).addBox(id, msglVec3{-hw - 0.05, marqueeY + marqueeH*0.5, marqueeZ + 0.01}, 0.032, marqueeH*0.5+0.03, 0.09)
	b.s(msglSlotGoldTrim).addBox(id, msglVec3{hw + 0.05, marqueeY + marqueeH*0.5, marqueeZ + 0.01}, 0.032, marqueeH*0.5+0.03, 0.09)
	// Decorative central crest / finial atop marquee
	b.s(msglSlotCreamWood).addDiscZ(id, msglVec3{0, marqueeY + marqueeH + 0.06, marqueeZ + 0.02}, 0.24, 0.06, 16)
	b.s(msglSlotGoldTrim).addSphere(id, msglVec3{0, marqueeY + marqueeH + 0.30, marqueeZ + 0.02}, 0.055, 0.07, 0.055, 6, 10)

	// Glowing marquee bulbs along top and bottom marquee trim
	bulbCount := int(math.Max(8, math.Round(W/0.28)))
	for i := 0; i < bulbCount; i++ {
		u := (float64(i) + 0.5) / float64(bulbCount)
		bx := (-hw + 0.12) + u*(W-0.24)
		for _, by := range []float64{marqueeY + 0.04, marqueeY + marqueeH - 0.04} {
			b.s(msglSlotGoldTrim).addCylinder(msglTranslate(bx, by, marqueeZ+0.07).compose(msglRotateX(math.Pi*0.5)),
				msglVec3{}, 0.022, 0.018, 0.022, 8, false, true)
			b.s(msglSlotEmissive).addSphere(id, msglVec3{bx, by, marqueeZ + 0.105}, 0.026, 0.026, 0.028, 6, 10)
		}
	}
	// Interior overhead gallery work-lights under canopy
	for i := 0; i < 3; i++ {
		lx := -hw*0.55 + float64(i)*hw*0.55
		b.s(msglSlotGunmetal).addCylinder(id, msglVec3{lx, marqueeY - 0.08, -hd * 0.10}, 0.07, 0.025, 0.06, 10, false, true)
		b.s(msglSlotEmissive).addSphere(id, msglVec3{lx, marqueeY - 0.10, -hd * 0.10}, 0.032, 0.032, 0.032, 5, 8)
	}
}

func msglBuildWestern(b *msglBuilder, opts msglOptions) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	hw, hd := W*0.5, D*0.5
	id := msglIdentity()

	// 1. Timber sill deck at shooter end and compacted wood base rails.
	b.s(msglSlotTimber).addBox(id, msglVec3{0, 0.035, hd - 0.36}, hw, 0.035, 0.36)
	b.s(msglSlotDarkWood).addBox(id, msglVec3{-hw + 0.12, 0.03, 0}, 0.08, 0.03, hd)
	b.s(msglSlotDarkWood).addBox(id, msglVec3{hw - 0.12, 0.03, 0}, 0.08, 0.03, hd)

	// 2. Split-log outdoor backstop wall at -Z.
	backZ := -hd + 0.18
	logR := 0.095
	logCount := int(math.Max(8, math.Round(W/(logR*1.85))))
	logStep := W / float64(logCount)
	for i := 0; i < logCount; i++ {
		lx := -hw + (float64(i)+0.5)*logStep
		lh := H*0.86 + b.rng.rangeF(-0.14, 0.14)
		slot := msglSlotTimber
		if i%3 == 0 {
			slot = msglSlotDarkWood
		}
		b.s(slot).addCylinder(id, msglVec3{lx, 0, backZ}, logR, logR*0.92, lh, 10, true, true)
	}
	// Horizontal timber cross-beams & iron strap brackets binding the split-log wall
	for _, by := range []float64{H * 0.25, H * 0.65} {
		b.s(msglSlotDarkWood).addBox(id, msglVec3{0, by, backZ + logR + 0.03}, hw+0.04, 0.065, 0.04)
		b.s(msglSlotGunmetal).addBox(id, msglVec3{-hw + 0.15, by, backZ + logR + 0.072}, 0.04, 0.07, 0.01)
		b.s(msglSlotGunmetal).addBox(id, msglVec3{hw - 0.15, by, backZ + logR + 0.072}, 0.04, 0.07, 0.01)
	}

	// 3. Hay-bale bullet trap stacked in front of the split-log backstop.
	baleW, baleH, baleD := 0.78, 0.42, 0.46
	baleZ := backZ + logR + baleD*0.5 + 0.08
	cols := int(math.Max(2, math.Floor((W-0.3)/baleW)))
	rowSpan := float64(cols) * baleW
	for c := 0; c < cols; c++ {
		bx := -rowSpan*0.5 + (float64(c)+0.5)*baleW + b.rng.rangeF(-0.02, 0.02)
		b.s(msglSlotHay).addBox(id, msglVec3{bx, baleH * 0.5, baleZ}, baleW*0.48, baleH*0.49, baleD*0.48)
		// Twine straps around bale
		for _, off := range []float64{-0.22, 0.22} {
			b.s(msglSlotDarkWood).addBox(id, msglVec3{bx + off, baleH * 0.5, baleZ}, 0.012, baleH*0.505, baleD*0.495)
		}
	}
	// Second staggered row of hay bales
	if cols >= 2 {
		for c := 0; c < cols-1; c++ {
			bx := -rowSpan*0.5 + (float64(c)+1.0)*baleW + b.rng.rangeF(-0.02, 0.02)
			b.s(msglSlotHay).addBox(id, msglVec3{bx, baleH * 1.48, baleZ - 0.03}, baleW*0.47, baleH*0.48, baleD*0.46)
			for _, off := range []float64{-0.21, 0.21} {
				b.s(msglSlotDarkWood).addBox(id, msglVec3{bx + off, baleH * 1.48, baleZ - 0.03}, 0.012, baleH*0.495, baleD*0.475)
			}
		}
	}

	// 4. Timber rail target shelf lined with green glass bottles & tin cans.
	shelfY := math.Min(1.12, H*0.42)
	shelfZ := baleZ + baleD*0.5 + 0.34
	shelfW := W * 0.72
	// A-frame wooden supports at both ends of shelf
	for _, side := range []float64{-1, 1} {
		px := side * (shelfW*0.5 - 0.16)
		b.s(msglSlotTimber).addTube(msglVec3{px, 0, shelfZ - 0.24}, msglVec3{px, shelfY, shelfZ}, 0.048, 0.042, 8)
		b.s(msglSlotTimber).addTube(msglVec3{px, 0, shelfZ + 0.24}, msglVec3{px, shelfY, shelfZ}, 0.048, 0.042, 8)
		b.s(msglSlotDarkWood).addBox(id, msglVec3{px, shelfY * 0.42, shelfZ}, 0.03, 0.035, 0.20)
	}
	// Plank shelf surface
	b.s(msglSlotTimber).addBox(id, msglVec3{0, shelfY + 0.025, shelfZ}, shelfW*0.5, 0.028, 0.14)

	// Glass bottles & tin cans on the rail shelf
	for ti := 0; ti < opts.Targets; ti++ {
		u := (float64(ti) + 0.5) / float64(opts.Targets)
		tx := -shelfW*0.44 + u*shelfW*0.88 + b.rng.rangeF(-0.02, 0.02)
		tz := shelfZ + b.rng.rangeF(-0.03, 0.03)
		toppled := b.rng.float64() < 0.16
		if ti%2 == 0 {
			// Green glass bottle
			bxf := msglTranslate(tx, shelfY+0.053, tz)
			if toppled {
				bxf = msglTranslate(tx, shelfY+0.09, tz).compose(msglRotateY(b.rng.rangeF(-0.8, 0.8))).compose(msglRotateZ(math.Pi * 0.48))
			}
			b.s(msglSlotGlassGreen).addCylinder(bxf, msglVec3{0, 0, 0}, 0.038, 0.038, 0.14, 12, true, false)
			b.s(msglSlotGlassGreen).addCylinder(bxf, msglVec3{0, 0.14, 0}, 0.038, 0.015, 0.055, 12, false, false)
			b.s(msglSlotGlassGreen).addCylinder(bxf, msglVec3{0, 0.195, 0}, 0.015, 0.014, 0.065, 10, false, true)
			b.s(msglSlotGlassGreen).addTorus(bxf.compose(msglTranslate(0, 0.258, 0)), msglVec3{}, 0.016, 0.004, 10, 5)
		} else {
			// Brushed steel tin can with red paper band
			cxf := msglTranslate(tx, shelfY+0.053, tz)
			if toppled {
				cxf = msglTranslate(tx, shelfY+0.095, tz).compose(msglRotateY(b.rng.rangeF(-0.8, 0.8))).compose(msglRotateX(math.Pi * 0.5))
			}
			b.s(msglSlotBrushedSteel).addCylinder(cxf, msglVec3{0, 0, 0}, 0.042, 0.042, 0.125, 12, true, true)
			b.s(msglSlotBullseyeRed).addCylinder(cxf, msglVec3{0, 0.022, 0}, 0.0435, 0.0435, 0.080, 12, false, false)
		}
	}

	// 5. Flanking painted concentric bullseye boards on wooden posts.
	for _, side := range []float64{-1, 1} {
		bx := side * (hw - 0.42)
		bz := shelfZ - 0.12
		postH := math.Min(1.65, H*0.62)
		b.s(msglSlotTimber).addBox(id, msglVec3{bx, postH * 0.5, bz - 0.05}, 0.045, postH*0.5, 0.045)
		boardXF := msglTranslate(bx, postH-0.24, bz+0.02).compose(msglRotateY(-side * 0.18))
		b.s(msglSlotTimber).addBox(boardXF, msglVec3{0, 0, -0.022}, 0.28, 0.28, 0.02)
		b.addBullseyeDisc(boardXF, 0.24, 0.018)
	}

	// 6. Rustic timber overhead range sign arch & hanging frontier lanterns.
	postX := hw - 0.16
	frontZ := hd - 0.24
	for _, side := range []float64{-1, 1} {
		b.s(msglSlotTimber).addCylinder(id, msglVec3{side * postX, 0.07, frontZ}, 0.075, 0.068, H-0.14, 10, true, true)
		// Diagonal knee braces
		b.s(msglSlotDarkWood).addTube(msglVec3{side * postX, H - 0.65, frontZ}, msglVec3{side * (postX - 0.45), H - 0.18, frontZ}, 0.036, 0.036, 8)
		// Hanging lantern on iron hook
		lx := side * (postX - 0.26)
		ly := H - 0.52
		b.s(msglSlotGunmetal).addTube(msglVec3{side * postX, ly + 0.16, frontZ}, msglVec3{lx, ly + 0.16, frontZ}, 0.012, 0.012, 8)
		b.s(msglSlotGunmetal).addCylinder(id, msglVec3{lx, ly + 0.09, frontZ}, 0.085, 0.025, 0.055, 8, true, true)
		b.s(msglSlotGunmetal).addCylinder(id, msglVec3{lx, ly - 0.07, frontZ}, 0.065, 0.075, 0.03, 8, true, true)
		b.s(msglSlotEmissive).addCylinder(id, msglVec3{lx, ly - 0.04, frontZ}, 0.048, 0.054, 0.13, 8, false, false)
	}
	// Top cross-beam & weathered western signboard
	b.s(msglSlotTimber).addCylinder(msglTranslate(-hw, H-0.14, frontZ).compose(msglRotateZ(-math.Pi*0.5)), msglVec3{}, 0.072, 0.072, W, 10, true, true)
	b.s(msglSlotDarkWood).addBox(id, msglVec3{0, H - 0.36, frontZ + 0.04}, math.Min(1.1, W*0.32), 0.14, 0.03)
	b.s(msglSlotGoldTrim).addBox(id, msglVec3{0, H - 0.36, frontZ + 0.065}, math.Min(1.04, W*0.30), 0.10, 0.012)

	// 7. Shooter's split-rail firing rest & propped lever-action rifles.
	railH := 0.92
	b.s(msglSlotTimber).addCylinder(msglTranslate(-postX, railH, frontZ).compose(msglRotateZ(-math.Pi*0.5)), msglVec3{}, 0.048, 0.048, 2*postX, 10, true, true)
	if opts.Rifles > 0 {
		usableW := W - 1.1
		for i := 0; i < opts.Rifles; i++ {
			t := 0.5
			if opts.Rifles > 1 {
				t = float64(i) / float64(opts.Rifles-1)
			}
			rx := -usableW*0.5 + t*usableW
			rxf := msglTranslate(rx, railH+0.095, frontZ-0.02).compose(msglRotateY(b.rng.rangeF(-0.18, 0.18)))
			b.addGalleryRifle(rxf, true)
		}
	}
}

func msglBuildTactical(b *msglBuilder, opts msglOptions) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	hw, hd := W*0.5, D*0.5
	id := msglIdentity()

	floorH := 0.06
	wallT := 0.10
	benchH := 0.96
	benchD := math.Min(0.62, D*0.26)

	// 1. Rubberized concrete lane floor & yellow safety firing-line strip.
	b.s(msglSlotPadding).addBox(id, msglVec3{0, floorH * 0.5, 0}, hw, floorH*0.5, hd)
	b.s(msglSlotTargetYellow).addBox(id, msglVec3{0, floorH + 0.004, hd - benchD - 0.18}, hw-wallT, 0.004, 0.055)

	// 2. Armored side lane dividers with acoustic foam panels & lane stripes.
	for _, side := range []float64{-1, 1} {
		wx := side * (hw - wallT*0.5)
		b.s(msglSlotBrushedSteel).addBox(id, msglVec3{wx, floorH + (H-floorH)*0.5, 0}, wallT*0.5, (H-floorH)*0.5, hd)
		// Inner dark acoustic foam panel
		b.s(msglSlotPadding).addBox(id, msglVec3{side * (hw - wallT - 0.018), floorH + (H-floorH)*0.48, 0.08}, 0.018, (H-floorH)*0.42, hd-0.25)
		// Yellow safety accent stripe along interior divider
		b.s(msglSlotTargetYellow).addBox(id, msglVec3{side * (hw - wallT - 0.038), benchH + 0.36, hd * 0.35}, 0.006, 0.035, hd*0.55)
	}

	// 3. Angled steel bullet-trap backstop at -Z & overhead ricochet baffles.
	trapZ := -hd + 0.28
	b.s(msglSlotGunmetal).addBox(id, msglVec3{0, floorH + (H-floorH)*0.5, -hd + 0.04}, hw, (H-floorH)*0.5, 0.04)
	// Angled lower and upper armored steel deflection plates
	trapH := H - floorH
	b.s(msglSlotBrushedSteel).addBox(
		msglTranslate(0, floorH+trapH*0.30, trapZ).compose(msglRotateX(0.42)),
		msglVec3{}, hw-wallT, trapH*0.34, 0.035)
	b.s(msglSlotBrushedSteel).addBox(
		msglTranslate(0, floorH+trapH*0.76, trapZ).compose(msglRotateX(-0.36)),
		msglVec3{}, hw-wallT, trapH*0.28, 0.035)

	// Overhead angled ceiling steel baffles
	baffleCount := int(math.Max(3, math.Round(D/0.65)))
	for i := 0; i < baffleCount; i++ {
		u := (float64(i) + 0.5) / float64(baffleCount)
		bz := -hd + 0.45 + u*(D-0.90)
		bxf := msglTranslate(0, H-0.18, bz).compose(msglRotateX(0.32))
		b.s(msglSlotBrushedSteel).addBox(bxf, msglVec3{}, hw-wallT, 0.022, 0.24)
		b.s(msglSlotGunmetal).addBox(id, msglVec3{0, H - 0.03, bz}, hw, 0.03, 0.05)
	}

	// 4. Padded shooting bench, brass tray & target-retrieval control box.
	benchZ := hd - benchD*0.5 - 0.06
	benchW := W - 2*wallT - 0.08
	// Steel bench legs & frame
	b.s(msglSlotGunmetal).addBox(id, msglVec3{0, benchH - 0.04, benchZ}, benchW*0.5, 0.025, benchD*0.48)
	for _, sx := range []float64{-benchW*0.5 + 0.06, benchW*0.5 - 0.06} {
		b.s(msglSlotGunmetal).addBox(id, msglVec3{sx, floorH + (benchH-floorH)*0.5, benchZ}, 0.032, (benchH-floorH)*0.5, benchD*0.42)
	}
	// Thick padded shooting mat top
	b.s(msglSlotPadding).addBox(id, msglVec3{0, benchH + 0.015, benchZ}, benchW*0.49, 0.028, benchD*0.49)
	// Side brass-catcher tray
	b.s(msglSlotBrushedSteel).addBox(id, msglVec3{benchW*0.5 - 0.14, benchH + 0.05, benchZ - 0.04}, 0.12, 0.025, 0.16)
	// Wall-mounted digital target-carrier control panel
	ctrlX := -hw + wallT + 0.06
	b.s(msglSlotGunmetal).addBox(id, msglVec3{ctrlX, benchH + 0.24, benchZ + 0.04}, 0.045, 0.11, 0.08)
	b.s(msglSlotEmissive).addBox(id, msglVec3{ctrlX + 0.048, benchH + 0.28, benchZ + 0.04}, 0.005, 0.025, 0.045)
	b.s(msglSlotTargetYellow).addBox(id, msglVec3{ctrlX + 0.048, benchH + 0.20, benchZ + 0.02}, 0.008, 0.014, 0.014)
	b.s(msglSlotBullseyeRed).addBox(id, msglVec3{ctrlX + 0.048, benchH + 0.20, benchZ + 0.06}, 0.008, 0.014, 0.014)

	// Bench shooting rests / rifles
	if opts.Rifles > 0 {
		usableW := benchW - 0.50
		for i := 0; i < opts.Rifles; i++ {
			t := 0.5
			if opts.Rifles > 1 {
				t = float64(i) / float64(opts.Rifles-1)
			}
			rx := -usableW*0.5 + t*usableW
			// Rest sandbag / cradle
			b.s(msglSlotPadding).addBox(id, msglVec3{rx, benchH + 0.065, benchZ - 0.08}, 0.06, 0.032, 0.08)
			rxf := msglTranslate(rx, benchH+0.125, benchZ+0.02).compose(msglRotateY(b.rng.rangeF(-0.08, 0.08)))
			b.addGalleryRifle(rxf, false)
		}
	}

	// 5. Overhead motorized paper-target carrier rail(s) & illuminated target spotlights.
	lanes := 1
	if W >= 3.0 {
		lanes = 2
	}
	railY := H - 0.36
	railZ0, railZ1 := -hd+0.42, hd-0.25

	for l := 0; l < lanes; l++ {
		lx := 0.0
		if lanes > 1 {
			lx = -W*0.23 + float64(l)*W*0.46
		}
		// Extruded overhead aluminum I-beam rail
		b.s(msglSlotBrushedSteel).addBox(id, msglVec3{lx, railY, 0.5 * (railZ0 + railZ1)}, 0.038, 0.042, 0.5*(railZ1-railZ0))
		b.s(msglSlotGunmetal).addBox(id, msglVec3{lx, railY + 0.048, 0.5 * (railZ0 + railZ1)}, 0.052, 0.012, 0.5*(railZ1-railZ0))

		// Motorized carrier trolley positioned downrange
		trolleyZ := -hd + 0.72 + b.rng.rangeF(0.0, 0.38)
		b.s(msglSlotGunmetal).addBox(id, msglVec3{lx, railY - 0.045, trolleyZ}, 0.075, 0.045, 0.14)
		// Twin steel hanger rods & spring clips
		cardW := math.Min(0.46, W*0.24)
		cardH := 0.62
		cardTopY := railY - 0.24
		for _, sx := range []float64{-cardW * 0.36, cardW * 0.36} {
			b.s(msglSlotBrushedSteel).addTube(msglVec3{lx + sx, railY - 0.08, trolleyZ}, msglVec3{lx + sx, cardTopY, trolleyZ}, 0.008, 0.008, 8)
			b.s(msglSlotGunmetal).addBox(id, msglVec3{lx + sx, cardTopY, trolleyZ}, 0.018, 0.022, 0.018)
		}
		// Hanging paper target card with concentric bullseye
		cardCenterY := cardTopY - cardH*0.5
		b.s(msglSlotBullseyeWhite).addBox(id, msglVec3{lx, cardCenterY, trolleyZ}, cardW*0.5, cardH*0.5, 0.006)
		b.addBullseyeDisc(msglTranslate(lx, cardCenterY+0.04, trolleyZ+0.008), cardW*0.36, 0.008)

		// Illuminated target spotlight aimed at the hanging target
		spotZ := trolleyZ + 0.55
		spotXF := msglTranslate(lx, railY-0.08, spotZ).compose(msglRotateX(0.65))
		b.s(msglSlotGunmetal).addCylinder(spotXF, msglVec3{0, -0.09, 0}, 0.055, 0.036, 0.14, 12, false, true)
		b.s(msglSlotEmissive).addCylinder(spotXF, msglVec3{0, -0.105, 0}, 0.050, 0.050, 0.018, 12, true, true)
	}

	// Overhead lane fluorescent fixture bar above the shooting bench
	b.s(msglSlotBrushedSteel).addBox(id, msglVec3{0, H - 0.28, benchZ - 0.05}, benchW*0.40, 0.028, 0.09)
	b.s(msglSlotEmissive).addBox(id, msglVec3{0, H - 0.312, benchZ - 0.05}, benchW*0.38, 0.010, 0.07)

	// 6. Downrange steel popper plate rack along the backstop floor (scaled by opts.Targets).
	rackW := W - 2*wallT - 0.40
	rackZ := trapZ + 0.28
	b.s(msglSlotGunmetal).addBox(id, msglVec3{0, floorH + 0.06, rackZ}, rackW*0.5, 0.06, 0.08)
	for ti := 0; ti < opts.Targets; ti++ {
		u := (float64(ti) + 0.5) / float64(opts.Targets)
		px := -rackW*0.45 + u*rackW*0.90
		knocked := b.rng.float64() < 0.20
		pxf := msglTranslate(px, floorH+0.12, rackZ)
		if knocked {
			pxf = pxf.compose(msglRotateX(-1.25))
		}
		b.s(msglSlotBrushedSteel).addBox(pxf, msglVec3{0, 0.14, 0}, 0.048, 0.14, 0.012)
		b.s(msglSlotTargetYellow).addDiscZ(pxf, msglVec3{0, 0.27, 0.008}, 0.062, 0.014, 12)
	}
}

type msglMatSpec struct {
	name      string
	color     [3]float64
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
}

func msglMaterialSpecs(opts msglOptions) [msglSlotCount]msglMatSpec {
	emissiveColor := [3]float64{0.55, 0.54, 0.51}
	emissiveVec := math3d.Vec3{}
	emissiveRough := float32(0.38)
	if opts.Lit {
		emissiveRough = 0.15
		if opts.Style == msglStyleTactical {
			emissiveColor = [3]float64{0.93, 0.96, 1.0}
			emissiveVec = math3d.Vec3{X: 1.6, Y: 1.75, Z: 1.9}
		} else {
			emissiveColor = [3]float64{1.0, 0.95, 0.78}
			emissiveVec = math3d.Vec3{X: 1.8, Y: 1.45, Z: 0.75}
		}
	}

	return [msglSlotCount]msglMatSpec{
		msglSlotRedWood:       {name: "carnival_red_wood", color: [3]float64{0.72, 0.14, 0.13}, roughness: 0.46, metallic: 0.0},
		msglSlotCreamWood:     {name: "carnival_cream_wood", color: [3]float64{0.94, 0.89, 0.78}, roughness: 0.48, metallic: 0.0},
		msglSlotGoldTrim:      {name: "brass_gold_trim", color: [3]float64{0.83, 0.64, 0.22}, roughness: 0.28, metallic: 0.85},
		msglSlotTimber:        {name: "weathered_timber", color: [3]float64{0.48, 0.31, 0.18}, roughness: 0.72, metallic: 0.0},
		msglSlotDarkWood:      {name: "dark_walnut_wood", color: [3]float64{0.25, 0.15, 0.09}, roughness: 0.62, metallic: 0.0},
		msglSlotTargetYellow:  {name: "target_yellow_metal", color: [3]float64{0.91, 0.73, 0.14}, roughness: 0.34, metallic: 0.42},
		msglSlotBullseyeRed:   {name: "bullseye_red", color: [3]float64{0.80, 0.16, 0.16}, roughness: 0.44, metallic: 0.05},
		msglSlotBullseyeWhite: {name: "bullseye_white", color: [3]float64{0.95, 0.94, 0.91}, roughness: 0.78, metallic: 0.0},
		msglSlotGunmetal:      {name: "dark_gunmetal", color: [3]float64{0.17, 0.19, 0.21}, roughness: 0.35, metallic: 0.88},
		msglSlotBrushedSteel:  {name: "brushed_steel", color: [3]float64{0.54, 0.57, 0.60}, roughness: 0.32, metallic: 0.85},
		msglSlotGlassGreen:    {name: "bottle_glass_green", color: [3]float64{0.18, 0.43, 0.26}, roughness: 0.14, metallic: 0.05},
		msglSlotHay:           {name: "hay_bale", color: [3]float64{0.77, 0.64, 0.33}, roughness: 0.92, metallic: 0.0},
		msglSlotPlushPink:     {name: "plush_prize_pink", color: [3]float64{0.84, 0.36, 0.51}, roughness: 0.88, metallic: 0.0},
		msglSlotPlushBlue:     {name: "plush_prize_blue", color: [3]float64{0.27, 0.51, 0.72}, roughness: 0.88, metallic: 0.0},
		msglSlotPadding:       {name: "tactical_padding", color: [3]float64{0.14, 0.16, 0.19}, roughness: 0.84, metallic: 0.0},
		msglSlotEmissive:      {name: "gallery_lights", color: emissiveColor, roughness: emissiveRough, metallic: 0.0, emissive: emissiveVec},
	}
}

func msglBuildScene(opts msglOptions) (*scenemodel.Built, msglReport, error) {
	b := msglNewBuilder(opts.Seed)
	switch opts.Style {
	case msglStyleCarnival:
		msglBuildCarnival(b, opts)
	case msglStyleWestern:
		msglBuildWestern(b, opts)
	case msglStyleTactical:
		msglBuildTactical(b, opts)
	default:
		return nil, msglReport{}, fmt.Errorf("gen mesh shootinggallery: unsupported style %q", opts.Style)
	}

	// Ground mesh cleanly on Y = 0.
	minY := math.Inf(1)
	for _, sub := range b.slots {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(minY)
		for _, sub := range b.slots {
			for i := range sub.positions {
				sub.positions[i].Y -= shift
			}
		}
	}

	specs := msglMaterialSpecs(opts)
	parts := make([]scenemodel.Part, 0, msglSlotCount)
	matNames := make([]string, 0, msglSlotCount)
	hasEmissive := false

	for i := msglSlot(0); i < msglSlotCount; i++ {
		sub := b.slots[i]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		sp := specs[i]
		if sp.emissive.X > 0 || sp.emissive.Y > 0 || sp.emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sp.name,
			BaseColor: math3d.Vec4{
				X: float32(sp.color[0]),
				Y: float32(sp.color[1]),
				Z: float32(sp.color[2]),
				W: 1.0,
			},
			Roughness: sp.roughness,
			Metallic:  sp.metallic,
			Emissive:  sp.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sp.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("shooting_gallery")
	if err := root.AddChild(node); err != nil {
		return nil, msglReport{}, fmt.Errorf("gen mesh shootinggallery: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"shooting_gallery": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "shooting_gallery",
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

	rep := msglReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Lit:         opts.Lit,
		Rifles:      opts.Rifles,
		Targets:     opts.Targets,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   msglCleanVec3(bMin),
		BoundsMax:   msglCleanVec3(bMax),
	}
	return built, rep, nil
}

func msglCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func msglWriteGLB(outPath string, opts msglOptions) (msglReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msglReport{}, errors.New("gen mesh shootinggallery: output path is required")
	}

	built, rep, err := msglBuildScene(opts)
	if err != nil {
		return msglReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msglReport{}, fmt.Errorf("gen mesh shootinggallery: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msglReport{}, fmt.Errorf("gen mesh shootinggallery: mkdir: %w", err)
	}
	if err := msglWriteFileAtomic(outPath, glbBytes); err != nil {
		return msglReport{}, fmt.Errorf("gen mesh shootinggallery: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func msglWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshshootinggallery-*.tmp")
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
