package meshda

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
	mdaisDefaultStyle  = "royal"
	mdaisDefaultWidth  = 6.0
	mdaisDefaultDepth  = 6.0
	mdaisDefaultHeight = 1.8
	mdaisDefaultSteps  = 3
	mdaisMinSteps      = 2
	mdaisMaxSteps      = 5
	mdaisDefaultSeed   = int64(1)
)

var MeshdaisCommand = &clikit.Command{
	Name:    "meshdais",
	Summary: "Generate procedural ceremonial throne, arcane ritual, and sci-fi command dais GLBs (royal, arcane, scifi)",
	Define:  mdaisDefine,
}

type mdaisOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Steps  int
	Lit    bool
	Seed   int64
}

type mdaisReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Steps     int        `json:"steps"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdaisResult struct {
	clikit.Result
	mdaisReport
}

func mdaisDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		steps   int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdaisDefaultStyle, "dais `style`: royal, arcane, or scifi")
	fs.Float64Var(&width, "width", mdaisDefaultWidth, "overall dais `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mdaisDefaultDepth, "overall dais `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mdaisDefaultHeight, "overall dais `height` in meters (> 0)")
	fs.IntVar(&steps, "steps", mdaisDefaultSteps, "number of platform step `tiers` (2..5)")
	fs.BoolVar(&lit, "lit", true, "illuminate corner braziers, arcane floor runes, or sci-fi holo-ring strips")
	fs.Int64Var(&seed, "seed", mdaisDefaultSeed, "deterministic PRNG `seed` for subtle architectural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dais takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dais needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "royal", "arcane", "scifi":
		default:
			return clikit.Usagef("-style must be royal, arcane, or scifi, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if steps < mdaisMinSteps || steps > mdaisMaxSteps {
			return clikit.Usagef("-steps must be in [%d, %d], got %d", mdaisMinSteps, mdaisMaxSteps, steps)
		}

		opts := mdaisOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Steps:  steps,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mdaisWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdaisResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshdais"},
			mdaisReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, steps=%d, lit=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Steps, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// Deterministic xorshift64* PRNG.
type mdaisRNG struct {
	state uint64
}

func mdaisNewRNG(seed int64) *mdaisRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mdaisRNG{state: s}
}

func (r *mdaisRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mdaisRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mdaisRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// 3D vector helper.
type mdaisVec3 struct {
	x, y, z float64
}

func (v mdaisVec3) add(o mdaisVec3) mdaisVec3 { return mdaisVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mdaisVec3) sub(o mdaisVec3) mdaisVec3 { return mdaisVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mdaisVec3) mul(s float64) mdaisVec3   { return mdaisVec3{v.x * s, v.y * s, v.z * s} }
func (v mdaisVec3) dot(o mdaisVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v mdaisVec3) cross(o mdaisVec3) mdaisVec3 {
	return mdaisVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}

func (v mdaisVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mdaisVec3) norm() mdaisVec3 {
	l := v.len()
	if l < 1e-12 {
		return mdaisVec3{0, 1, 0}
	}
	return mdaisVec3{v.x / l, v.y / l, v.z / l}
}

func (v mdaisVec3) toMath3d() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

// Submesh accumulator.
type mdaisSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mdaisSubmesh) addVertex(p, n mdaisVec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	n = n.norm()
	sm.positions = append(sm.positions, p.toMath3d())
	sm.normals = append(sm.normals, n.toMath3d())
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mdaisSubmesh) addTri(a, b, c mdaisVec3, ua, va, ub, vb, uc, vc float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.len() < 1e-12 {
		return
	}
	n = n.norm()
	ia := sm.addVertex(a, n, ua, va)
	ib := sm.addVertex(b, n, ub, vb)
	ic := sm.addVertex(c, n, uc, vc)
	sm.indices = append(sm.indices, ia, ib, ic)
}

func (sm *mdaisSubmesh) addQuad(a, b, c, d mdaisVec3, uScale, vScale float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.len() < 1e-12 {
		n = c.sub(a).cross(d.sub(a))
	}
	if n.len() < 1e-12 {
		return
	}
	n = n.norm()
	w := b.sub(a).len() * uScale
	h := d.sub(a).len() * vScale
	ia := sm.addVertex(a, n, 0, 0)
	ib := sm.addVertex(b, n, w, 0)
	ic := sm.addVertex(c, n, w, h)
	id := sm.addVertex(d, n, 0, h)
	sm.indices = append(sm.indices, ia, ib, ic, ia, ic, id)
}

func (sm *mdaisSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	sm.addQuad(mdaisVec3{x0, y0, z1}, mdaisVec3{x1, y0, z1}, mdaisVec3{x1, y1, z1}, mdaisVec3{x0, y1, z1}, 1, 1)
	// -Z back
	sm.addQuad(mdaisVec3{x1, y0, z0}, mdaisVec3{x0, y0, z0}, mdaisVec3{x0, y1, z0}, mdaisVec3{x1, y1, z0}, 1, 1)
	// +X right
	sm.addQuad(mdaisVec3{x1, y0, z1}, mdaisVec3{x1, y0, z0}, mdaisVec3{x1, y1, z0}, mdaisVec3{x1, y1, z1}, 1, 1)
	// -X left
	sm.addQuad(mdaisVec3{x0, y0, z0}, mdaisVec3{x0, y0, z1}, mdaisVec3{x0, y1, z1}, mdaisVec3{x0, y1, z0}, 1, 1)
	// +Y top
	sm.addQuad(mdaisVec3{x0, y1, z1}, mdaisVec3{x1, y1, z1}, mdaisVec3{x1, y1, z0}, mdaisVec3{x0, y1, z0}, 1, 1)
	// -Y bottom
	sm.addQuad(mdaisVec3{x0, y0, z0}, mdaisVec3{x1, y0, z0}, mdaisVec3{x1, y0, z1}, mdaisVec3{x0, y0, z1}, 1, 1)
}

func (sm *mdaisSubmesh) addOrientedBox(center, right, up, fwd mdaisVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	r := right.norm().mul(sx * 0.5)
	u := up.norm().mul(sy * 0.5)
	f := fwd.norm().mul(sz * 0.5)

	p000 := center.sub(r).sub(u).sub(f)
	p100 := center.add(r).sub(u).sub(f)
	p110 := center.add(r).add(u).sub(f)
	p010 := center.sub(r).add(u).sub(f)
	p001 := center.sub(r).sub(u).add(f)
	p101 := center.add(r).sub(u).add(f)
	p111 := center.add(r).add(u).add(f)
	p011 := center.sub(r).add(u).add(f)

	sm.addQuad(p001, p101, p111, p011, 1, 1) // +fwd
	sm.addQuad(p100, p000, p010, p110, 1, 1) // -fwd
	sm.addQuad(p101, p100, p110, p111, 1, 1) // +right
	sm.addQuad(p000, p001, p011, p010, 1, 1) // -right
	sm.addQuad(p011, p111, p110, p010, 1, 1) // +up
	sm.addQuad(p000, p100, p101, p001, 1, 1) // -up
}

func (sm *mdaisSubmesh) addYawBox(cx, cy, cz, sx, sy, sz, yaw float64) {
	cs, sn := math.Cos(yaw), math.Sin(yaw)
	right := mdaisVec3{cs, 0, -sn}
	up := mdaisVec3{0, 1, 0}
	fwd := mdaisVec3{sn, 0, cs}
	sm.addOrientedBox(mdaisVec3{cx, cy, cz}, right, up, fwd, sx, sy, sz)
}

// addChamferedSlab adds a vertical-sided slab with 45-degree chamfered corners in XZ.
func (sm *mdaisSubmesh) addChamferedSlab(cx, y0, cz, sx, sy, sz, chamfer float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hz := sx*0.5, sz*0.5
	c := chamfer
	if c < 0 {
		c = 0
	}
	maxC := math.Min(hx, hz) * 0.45
	if c > maxC {
		c = maxC
	}
	if c < 1e-5 {
		sm.addBox(cx, y0+sy*0.5, cz, sx, sy, sz)
		return
	}

	// Counter-clockwise perimeter when viewed from +Y (in XZ, +X right, +Z down-screen,
	// so CCW from +Y goes: (+hx-c, +hz) -> (+hx, +hz-c) -> (+hx, -hz+c) -> ...).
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

	y1 := y0 + sy
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		a := mdaisVec3{pts[i][0], y0, pts[i][1]}
		b := mdaisVec3{pts[j][0], y0, pts[j][1]}
		cPt := mdaisVec3{pts[j][0], y1, pts[j][1]}
		d := mdaisVec3{pts[i][0], y1, pts[i][1]}
		sm.addQuad(a, b, cPt, d, 1, 1)
	}

	topCenter := mdaisVec3{cx, y1, cz}
	botCenter := mdaisVec3{cx, y0, cz}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		p1t := mdaisVec3{pts[i][0], y1, pts[i][1]}
		p2t := mdaisVec3{pts[j][0], y1, pts[j][1]}
		sm.addTri(topCenter, p1t, p2t, 0.5, 0.5, (pts[i][0]-cx)/sx+0.5, (pts[i][1]-cz)/sz+0.5, (pts[j][0]-cx)/sx+0.5, (pts[j][1]-cz)/sz+0.5)

		p1b := mdaisVec3{pts[i][0], y0, pts[i][1]}
		p2b := mdaisVec3{pts[j][0], y0, pts[j][1]}
		sm.addTri(botCenter, p2b, p1b, 0.5, 0.5, (pts[j][0]-cx)/sx+0.5, (pts[j][1]-cz)/sz+0.5, (pts[i][0]-cx)/sx+0.5, (pts[i][1]-cz)/sz+0.5)
	}
}

// addPolyPrism builds an N-sided vertical or tapered elliptical prism.
func (sm *mdaisSubmesh) addPolyPrism(cx, y0, cz, rxBot, rzBot, rxTop, rzTop, h float64, sides int, angOff float64, capBot, capTop bool) {
	if h <= 1e-6 || sides < 3 {
		return
	}
	y1 := y0 + h
	step := 2.0 * math.Pi / float64(sides)

	for i := 0; i < sides; i++ {
		// Step clockwise in angle (a1 < a0) so cross product points outward (+R).
		a0 := angOff + float64(i)*step
		a1 := angOff + float64(i+1)*step
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0b := mdaisVec3{cx + c0*rxBot, y0, cz + s0*rzBot}
		p1b := mdaisVec3{cx + c1*rxBot, y0, cz + s1*rzBot}
		p1t := mdaisVec3{cx + c1*rxTop, y1, cz + s1*rzTop}
		p0t := mdaisVec3{cx + c0*rxTop, y1, cz + s0*rzTop}

		// Notice (p0b -> p1b) in XZ with increasing angle goes clockwise from +Y,
		// so p1b->p0b->p0t->p1t has outward normal.
		sm.addQuad(p1b, p0b, p0t, p1t, 1, 1)

		if capTop && (rxTop > 1e-6 && rzTop > 1e-6) {
			sm.addTri(mdaisVec3{cx, y1, cz}, p1t, p0t, 0.5, 0.5, 0.5+0.5*c1, 0.5+0.5*s1, 0.5+0.5*c0, 0.5+0.5*s0)
		}
		if capBot && (rxBot > 1e-6 && rzBot > 1e-6) {
			sm.addTri(mdaisVec3{cx, y0, cz}, p0b, p1b, 0.5, 0.5, 0.5+0.5*c0, 0.5+0.5*s0, 0.5+0.5*c1, 0.5+0.5*s1)
		}
	}
}

func (sm *mdaisSubmesh) addCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	sm.addPolyPrism(cx, y0, cz, rBot, rBot, rTop, rTop, h, segs, 0, capBot, capTop)
}

// addRing builds a flat-topped annular ring (elliptical if rx != rz).
func (sm *mdaisSubmesh) addRing(cx, y0, cz, rxIn, rzIn, rxOut, rzOut, h float64, segs int, angOff float64) {
	if h <= 1e-6 || segs < 3 || rxOut <= rxIn+1e-6 || rzOut <= rzIn+1e-6 {
		return
	}
	y1 := y0 + h
	step := 2.0 * math.Pi / float64(segs)

	for i := 0; i < segs; i++ {
		a0 := angOff + float64(i)*step
		a1 := angOff + float64(i+1)*step
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o0b := mdaisVec3{cx + c0*rxOut, y0, cz + s0*rzOut}
		o1b := mdaisVec3{cx + c1*rxOut, y0, cz + s1*rzOut}
		o1t := mdaisVec3{cx + c1*rxOut, y1, cz + s1*rzOut}
		o0t := mdaisVec3{cx + c0*rxOut, y1, cz + s0*rzOut}

		i0b := mdaisVec3{cx + c0*rxIn, y0, cz + s0*rzIn}
		i1b := mdaisVec3{cx + c1*rxIn, y0, cz + s1*rzIn}
		i1t := mdaisVec3{cx + c1*rxIn, y1, cz + s1*rzIn}
		i0t := mdaisVec3{cx + c0*rxIn, y1, cz + s0*rzIn}

		// Outer wall (outward)
		sm.addQuad(o1b, o0b, o0t, o1t, 1, 1)
		// Inner wall (inward)
		sm.addQuad(i0b, i1b, i1t, i0t, 1, 1)
		// Top ring face (+Y)
		sm.addQuad(o1t, o0t, i0t, i1t, 1, 1)
		// Bottom ring face (-Y)
		sm.addQuad(o0b, o1b, i1b, i0b, 1, 1)
	}
}

// addLathe sweeps a 2D [radius, y] profile around the Y axis centered at (cx, cz).
func (sm *mdaisSubmesh) addLathe(cx, cz float64, profile [][2]float64, segs int, angOff float64, capBot, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	step := 2.0 * math.Pi / float64(segs)

	for p := 0; p < len(profile)-1; p++ {
		r0, y0 := profile[p][0], profile[p][1]
		r1, y1 := profile[p+1][0], profile[p+1][1]
		for i := 0; i < segs; i++ {
			a0 := angOff + float64(i)*step
			a1 := angOff + float64(i+1)*step
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := mdaisVec3{cx + c0*r0, y0, cz + s0*r0}
			p10 := mdaisVec3{cx + c1*r0, y0, cz + s1*r0}
			p11 := mdaisVec3{cx + c1*r1, y1, cz + s1*r1}
			p01 := mdaisVec3{cx + c0*r1, y1, cz + s0*r1}

			if r0 < 1e-5 && r1 > 1e-5 {
				sm.addTri(mdaisVec3{cx, y0, cz}, p01, p11, 0.5, 0, float64(i)/float64(segs), 1, float64(i+1)/float64(segs), 1)
			} else if r1 < 1e-5 && r0 > 1e-5 {
				sm.addTri(p10, p00, mdaisVec3{cx, y1, cz}, float64(i+1)/float64(segs), 0, float64(i)/float64(segs), 0, 0.5, 1)
			} else if r0 > 1e-5 && r1 > 1e-5 {
				sm.addQuad(p10, p00, p01, p11, 1, 1)
			}
		}
	}

	if capBot && profile[0][0] > 1e-5 {
		r, y := profile[0][0], profile[0][1]
		ctr := mdaisVec3{cx, y, cz}
		for i := 0; i < segs; i++ {
			a0 := angOff + float64(i)*step
			a1 := angOff + float64(i+1)*step
			p0 := mdaisVec3{cx + math.Cos(a0)*r, y, cz + math.Sin(a0)*r}
			p1 := mdaisVec3{cx + math.Cos(a1)*r, y, cz + math.Sin(a1)*r}
			sm.addTri(ctr, p0, p1, 0.5, 0.5, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		}
	}
	if capTop && profile[len(profile)-1][0] > 1e-5 {
		r, y := profile[len(profile)-1][0], profile[len(profile)-1][1]
		ctr := mdaisVec3{cx, y, cz}
		for i := 0; i < segs; i++ {
			a0 := angOff + float64(i)*step
			a1 := angOff + float64(i+1)*step
			p0 := mdaisVec3{cx + math.Cos(a0)*r, y, cz + math.Sin(a0)*r}
			p1 := mdaisVec3{cx + math.Cos(a1)*r, y, cz + math.Sin(a1)*r}
			sm.addTri(ctr, p1, p0, 0.5, 0.5, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		}
	}
}

func (sm *mdaisSubmesh) addSphere(cx, cy, cz, r float64, latSegs, lonSegs int) {
	if r <= 1e-6 || latSegs < 3 || lonSegs < 3 {
		return
	}
	prof := make([][2]float64, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		phi := -math.Pi*0.5 + math.Pi*float64(i)/float64(latSegs)
		prof[i] = [2]float64{r * math.Cos(phi), cy + r*math.Sin(phi)}
	}
	sm.addLathe(cx, cz, prof, lonSegs, 0, false, false)
}

func (sm *mdaisSubmesh) addBeam(a, b mdaisVec3, width, height float64) {
	d := b.sub(a)
	l := d.len()
	if l < 1e-6 {
		return
	}
	fwd := d.mul(1.0 / l)
	upRef := mdaisVec3{0, 1, 0}
	if math.Abs(fwd.dot(upRef)) > 0.98 {
		upRef = mdaisVec3{1, 0, 0}
	}
	right := upRef.cross(fwd).norm()
	up := fwd.cross(right).norm()
	mid := a.add(b).mul(0.5)
	sm.addOrientedBox(mid, right, up, fwd, width, height, l)
}

// addRampWedge builds a solid triangular-profile sloped ramp ascending along dirXZ from (x0, z0) at yBase to (x1, z1) at yTop.
func (sm *mdaisSubmesh) addRampWedge(x0, z0, x1, z1, yBase, yTop, width float64) {
	dx, dz := x1-x0, z1-z0
	l := math.Hypot(dx, dz)
	if l < 1e-6 || yTop <= yBase+1e-6 || width <= 1e-6 {
		return
	}
	fx, fz := dx/l, dz/l
	// Right vector = up(0,1,0) x fwd(fx,0,fz) = (fz, 0, -fx)
	rx, rz := fz*width*0.5, -fx*width*0.5

	// Bottom 4 corners: start-left, start-right, end-right, end-left
	sl0 := mdaisVec3{x0 - rx, yBase, z0 - rz}
	sr0 := mdaisVec3{x0 + rx, yBase, z0 + rz}
	er0 := mdaisVec3{x1 + rx, yBase, z1 + rz}
	el0 := mdaisVec3{x1 - rx, yBase, z1 - rz}

	// Top edge at end (x1, z1, yTop)
	er1 := mdaisVec3{x1 + rx, yTop, z1 + rz}
	el1 := mdaisVec3{x1 - rx, yTop, z1 - rz}

	// Sloped top deck (normal points up and slightly back toward start)
	sm.addQuad(sl0, el1, er1, sr0, 1, 1)
	// Vertical back wall at high end
	sm.addQuad(er0, el0, el1, er1, 1, 1)
	// Bottom face
	sm.addQuad(el0, er0, sr0, sl0, 1, 1)
	// Right triangular cheek
	sm.addTri(sr0, er0, er1, 0, 0, l, 0, l, yTop-yBase)
	// Left triangular cheek
	sm.addTri(el0, sl0, el1, 0, 0, l, 0, 0, yTop-yBase)
}

// Multi-material submesh container.
type mdaisMeshes struct {
	primary           *mdaisSubmesh
	secondary         *mdaisSubmesh
	trim              *mdaisSubmesh
	accent            *mdaisSubmesh
	inlay             *mdaisSubmesh
	emissivePrimary   *mdaisSubmesh
	emissiveSecondary *mdaisSubmesh
}

func mdaisNewMeshes() *mdaisMeshes {
	return &mdaisMeshes{
		primary:           &mdaisSubmesh{},
		secondary:         &mdaisSubmesh{},
		trim:              &mdaisSubmesh{},
		accent:            &mdaisSubmesh{},
		inlay:             &mdaisSubmesh{},
		emissivePrimary:   &mdaisSubmesh{},
		emissiveSecondary: &mdaisSubmesh{},
	}
}

func (ms *mdaisMeshes) all() []*mdaisSubmesh {
	return []*mdaisSubmesh{
		ms.primary,
		ms.secondary,
		ms.trim,
		ms.accent,
		ms.inlay,
		ms.emissivePrimary,
		ms.emissiveSecondary,
	}
}

func mdaisBuildMaterials(opts mdaisOptions) [7]scenemodel.Material {
	switch opts.Style {
	case "arcane":
		runeMat := scenemodel.Material{
			Name:      "dais_glow",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.30, Z: 0.34, W: 1},
			Roughness: 0.64,
			Metallic:  0.0,
		}
		flameMat := scenemodel.Material{
			Name:      "dais_accent_glow",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.17, Z: 0.16, W: 1},
			Roughness: 0.92,
			Metallic:  0.0,
		}
		if opts.Lit {
			runeMat.BaseColor = math3d.Vec4{X: 0.32, Y: 0.94, Z: 1.0, W: 1}
			runeMat.Emissive = math3d.Vec3{X: 0.32, Y: 2.15, Z: 2.65}
			runeMat.Roughness = 0.14

			flameMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.62, Z: 0.18, W: 1}
			flameMat.Emissive = math3d.Vec3{X: 2.85, Y: 1.25, Z: 0.22}
			flameMat.Roughness = 0.14
		}
		return [7]scenemodel.Material{
			{
				Name:      "dais_basalt",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1},
				Roughness: 0.78,
				Metallic:  0.04,
			},
			{
				Name:      "dais_slate",
				BaseColor: math3d.Vec4{X: 0.25, Y: 0.27, Z: 0.31, W: 1},
				Roughness: 0.66,
				Metallic:  0.08,
			},
			{
				Name:      "dais_iron",
				BaseColor: math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1},
				Roughness: 0.44,
				Metallic:  0.84,
			},
			{
				Name:      "dais_bronze",
				BaseColor: math3d.Vec4{X: 0.46, Y: 0.37, Z: 0.24, W: 1},
				Roughness: 0.45,
				Metallic:  0.74,
			},
			{
				Name:      "dais_charcoal",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.09, Z: 0.09, W: 1},
				Roughness: 0.90,
				Metallic:  0.0,
			},
			runeMat,
			flameMat,
		}

	case "scifi":
		stripMat := scenemodel.Material{
			Name:      "dais_glow",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.20, Z: 0.24, W: 1},
			Roughness: 0.26,
			Metallic:  0.10,
		}
		holoMat := scenemodel.Material{
			Name:      "dais_accent_glow",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.22, Z: 0.28, W: 1},
			Roughness: 0.18,
			Metallic:  0.10,
		}
		if opts.Lit {
			stripMat.BaseColor = math3d.Vec4{X: 0.30, Y: 0.92, Z: 1.0, W: 1}
			stripMat.Emissive = math3d.Vec3{X: 0.28, Y: 2.05, Z: 2.55}
			stripMat.Roughness = 0.12

			holoMat.BaseColor = math3d.Vec4{X: 0.45, Y: 0.96, Z: 1.0, W: 1}
			holoMat.Emissive = math3d.Vec3{X: 0.55, Y: 2.40, Z: 2.85}
			holoMat.Roughness = 0.10
		}
		return [7]scenemodel.Material{
			{
				Name:      "dais_titanium",
				BaseColor: math3d.Vec4{X: 0.44, Y: 0.47, Z: 0.51, W: 1},
				Roughness: 0.36,
				Metallic:  0.78,
			},
			{
				Name:      "dais_gunmetal",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.24, W: 1},
				Roughness: 0.48,
				Metallic:  0.64,
			},
			{
				Name:      "dais_chrome",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.76, Z: 0.80, W: 1},
				Roughness: 0.24,
				Metallic:  0.88,
			},
			{
				Name:      "dais_hazard",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.62, Z: 0.08, W: 1},
				Roughness: 0.42,
				Metallic:  0.15,
			},
			{
				Name:      "dais_lens",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.12, Z: 0.16, W: 1},
				Roughness: 0.10,
				Metallic:  0.15,
			},
			stripMat,
			holoMat,
		}

	default: // royal
		flameMat := scenemodel.Material{
			Name:      "dais_glow",
			BaseColor: math3d.Vec4{X: 0.38, Y: 0.32, Z: 0.24, W: 1},
			Roughness: 0.72,
			Metallic:  0.0,
		}
		haloMat := scenemodel.Material{
			Name:      "dais_accent_glow",
			BaseColor: math3d.Vec4{X: 0.52, Y: 0.46, Z: 0.36, W: 1},
			Roughness: 0.64,
			Metallic:  0.12,
		}
		if opts.Lit {
			flameMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.84, Z: 0.45, W: 1}
			flameMat.Emissive = math3d.Vec3{X: 2.45, Y: 1.48, Z: 0.42}
			flameMat.Roughness = 0.15

			haloMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.92, Z: 0.72, W: 1}
			haloMat.Emissive = math3d.Vec3{X: 1.65, Y: 1.18, Z: 0.48}
			haloMat.Roughness = 0.18
		}
		return [7]scenemodel.Material{
			{
				Name:      "dais_marble",
				BaseColor: math3d.Vec4{X: 0.91, Y: 0.90, Z: 0.87, W: 1},
				Roughness: 0.24,
				Metallic:  0.0,
			},
			{
				Name:      "dais_travertine",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.74, Z: 0.66, W: 1},
				Roughness: 0.42,
				Metallic:  0.0,
			},
			{
				Name:      "dais_brass",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.66, Z: 0.26, W: 1},
				Roughness: 0.22,
				Metallic:  0.90,
			},
			{
				Name:      "dais_velvet",
				BaseColor: math3d.Vec4{X: 0.54, Y: 0.06, Z: 0.09, W: 1},
				Roughness: 0.88,
				Metallic:  0.0,
			},
			{
				Name:      "dais_verde_marble",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.20, Z: 0.17, W: 1},
				Roughness: 0.20,
				Metallic:  0.02,
			},
			flameMat,
			haloMat,
		}
	}
}

// mdaisBuildRoyal constructs a white Carrara marble & gilded brass stepped palace dais
// draped with a cascading crimson-and-gold velvet stair runner, brass stair rods,
// central floor medallion, and 4 gilded corner urn finials.
func mdaisBuildRoyal(ms *mdaisMeshes, opts mdaisOptions, rng *mdaisRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	steps := opts.Steps

	// Platform rises to ~46% of overall height; corner urn pedestals rise to full height.
	deckH := H * 0.46
	stepH := deckH / float64(steps)
	treadThick := math.Min(stepH*0.24, 0.065)
	riserH := stepH - treadThick

	// Lateral & depth inset per tier (front steps recede deeper than sides for ceremonial grand stairs).
	sideInset := math.Min(W*0.065, 0.34)
	frontInset := math.Min(D*0.095, 0.44)
	backInset := math.Min(D*0.045, 0.22)

	// Track each tier's footprint for runner and corner placement.
	type tierBounds struct {
		w, d, cz, yTop float64
	}
	tiers := make([]tierBounds, steps)

	for i := 0; i < steps; i++ {
		fi := float64(i)
		tw := W - 2.0*fi*sideInset
		td := D - fi*(frontInset+backInset)
		// Shift center slightly toward -Z as tiers ascend so front stairs are generous.
		tcz := -fi * (frontInset - backInset) * 0.5
		yBase := fi * stepH
		yTop := yBase + stepH
		chamfer := math.Min(tw, td) * 0.075

		tiers[i] = tierBounds{w: tw, d: td, cz: tcz, yTop: yTop}

		// Recessed warm travertine riser body.
		ms.secondary.addChamferedSlab(0, yBase, tcz, tw-0.05, riserH-0.008, td-0.05, chamfer*0.92)
		// Overhanging Carrara marble tread with chamfered corners.
		ms.primary.addChamferedSlab(0, yBase+riserH, tcz, tw, treadThick, td, chamfer)
		// Gilded brass nosing fillet beneath the marble overhang.
		ms.trim.addChamferedSlab(0, yBase+riserH-0.016, tcz, tw+0.014, 0.016, td+0.014, chamfer)
	}

	top := tiers[steps-1]

	// Cascading crimson-and-gold velvet stair runner (+Z front up all steps to rear throne zone).
	runnerW := math.Min(top.w*0.36, W*0.28)
	borderW := math.Max(runnerW*0.085, 0.045)
	carpetThick := 0.018
	rodR := math.Min(stepH*0.055, 0.016)

	// Floor landing hem in front of tier 0.
	frontZ0 := tiers[0].cz + tiers[0].d*0.5
	hemLen := math.Min(D*0.07, 0.32)
	ms.accent.addBox(0, carpetThick*0.5, frontZ0+hemLen*0.5, runnerW, carpetThick, hemLen)
	ms.trim.addBox(-runnerW*0.5+borderW*0.5, carpetThick*0.55, frontZ0+hemLen*0.5, borderW, carpetThick*1.1, hemLen+0.01)
	ms.trim.addBox(runnerW*0.5-borderW*0.5, carpetThick*0.55, frontZ0+hemLen*0.5, borderW, carpetThick*1.1, hemLen+0.01)
	ms.trim.addBox(0, carpetThick*0.55, frontZ0+hemLen+0.018, runnerW+0.01, carpetThick*1.1, 0.036)

	for i := 0; i < steps; i++ {
		tb := tiers[i]
		zFront := tb.cz + tb.d*0.5
		yBot := float64(i) * stepH
		yTop := tb.yTop

		// Vertical riser carpet drape.
		ms.accent.addBox(0, yBot+stepH*0.5, zFront+carpetThick*0.5+0.004, runnerW, stepH+carpetThick*0.5, carpetThick)
		ms.trim.addBox(-runnerW*0.5+borderW*0.5, yBot+stepH*0.5, zFront+carpetThick*0.55+0.004, borderW, stepH+carpetThick*0.5, carpetThick*1.08)
		ms.trim.addBox(runnerW*0.5-borderW*0.5, yBot+stepH*0.5, zFront+carpetThick*0.55+0.004, borderW, stepH+carpetThick*0.5, carpetThick*1.08)

		// Brass stair rod at inner crease of riser base.
		rodLen := runnerW + 0.14
		ms.trim.addOrientedBox(
			mdaisVec3{0, yBot + rodR*1.15, zFront + carpetThick + rodR*1.05},
			mdaisVec3{0, 1, 0},
			mdaisVec3{1, 0, 0},
			mdaisVec3{0, 0, 1},
			rodR*2.0, rodLen, rodR*2.0,
		)
		// Spherical brass rod finials on both ends.
		ms.trim.addSphere(-rodLen*0.5, yBot+rodR*1.15, zFront+carpetThick+rodR*1.05, rodR*1.55, 6, 8)
		ms.trim.addSphere(rodLen*0.5, yBot+rodR*1.15, zFront+carpetThick+rodR*1.05, rodR*1.55, 6, 8)

		// Horizontal tread runner segment.
		var zBack float64
		if i < steps-1 {
			zBack = tiers[i+1].cz + tiers[i+1].d*0.5
		} else {
			zBack = tb.cz - tb.d*0.36
		}
		segLen := zFront - zBack
		if segLen > 1e-4 {
			segCZ := (zFront + zBack) * 0.5
			ms.accent.addBox(0, yTop+carpetThick*0.5, segCZ, runnerW, carpetThick, segLen+carpetThick)
			ms.trim.addBox(-runnerW*0.5+borderW*0.5, yTop+carpetThick*0.55, segCZ, borderW, carpetThick*1.1, segLen+carpetThick)
			ms.trim.addBox(runnerW*0.5-borderW*0.5, yTop+carpetThick*0.55, segCZ, borderW, carpetThick*1.1, segLen+carpetThick)
		}
	}

	// Central focal floor medallion / inlay on top deck (centered slightly forward of rear throne pad).
	medR := math.Min(top.w, top.d) * 0.24
	medZ := top.cz + top.d*0.02
	ms.inlay.addCylinder(0, deckH, medZ, medR, medR, 0.012, 24, false, true)
	ms.trim.addRing(0, deckH, medZ, medR*0.92, medR*0.92, medR*1.03, medR*1.03, 0.018, 24, 0)
	ms.trim.addRing(0, deckH, medZ, medR*0.52, medR*0.52, medR*0.60, medR*0.60, 0.019, 24, 0)
	ms.emissiveSecondary.addRing(0, deckH, medZ, medR*0.70, medR*0.70, medR*0.76, medR*0.76, 0.017, 24, 0)

	// 8 gilded compass rays radiating inside the medallion.
	for i := 0; i < 8; i++ {
		a := float64(i) * math.Pi / 4.0
		rayLen := medR * 0.86
		rcx := math.Cos(a) * rayLen * 0.5
		rcz := medZ + math.Sin(a)*rayLen*0.5
		ms.trim.addYawBox(rcx, deckH+0.015, rcz, rayLen*0.95, 0.012, medR*0.055, -a)
	}

	// Raised rear throne sanctuary plinth on the top deck.
	padW := top.w * 0.42
	padD := top.d * 0.28
	padZ := top.cz - top.d*0.26
	padH := math.Min(stepH*0.35, 0.11)
	ms.primary.addChamferedSlab(0, deckH, padZ, padW, padH, padD, math.Min(padW, padD)*0.10)
	ms.trim.addChamferedSlab(0, deckH+padH-0.013, padZ, padW+0.02, 0.016, padD+0.02, math.Min(padW, padD)*0.10)

	// Low ceremonial marble & brass curbing along rear and side edges of the top deck.
	curbH := math.Min(H*0.11, 0.22)
	curbT := 0.14
	rearZ := top.cz - top.d*0.5 + curbT*0.5 + 0.04
	ms.primary.addBox(0, deckH+curbH*0.5, rearZ, top.w*0.76, curbH, curbT)
	ms.trim.addBox(0, deckH+curbH+0.014, rearZ, top.w*0.78, 0.028, curbT+0.03)
	for _, sx := range []float64{-1, 1} {
		sideX := sx * (top.w*0.5 - curbT*0.5 - 0.04)
		sideLen := top.d * 0.62
		sideZ := top.cz - top.d*0.08
		ms.primary.addBox(sideX, deckH+curbH*0.5, sideZ, curbT, curbH, sideLen)
		ms.trim.addBox(sideX, deckH+curbH+0.014, sideZ, curbT+0.03, 0.028, sideLen+0.02)
	}

	// 4 flanking corner pedestals with gilded brass classical urn finials & warm brazier glow.
	pedSize := math.Min(math.Min(W, D)*0.11, 0.58)
	pedTopH := deckH + (H-deckH)*0.48
	urnH := (H - pedTopH) * 0.88
	cornerOffX := top.w*0.5 + pedSize*0.18
	cornerFrontZ := tiers[0].cz + tiers[0].d*0.5 - pedSize*0.65
	cornerBackZ := top.cz - top.d*0.5 + pedSize*0.35

	corners := [4][2]float64{
		{-cornerOffX, cornerFrontZ},
		{cornerOffX, cornerFrontZ},
		{-cornerOffX, cornerBackZ},
		{cornerOffX, cornerBackZ},
	}

	for _, c := range corners {
		cx, cz := c[0], c[1]
		jitter := rng.rangeFloat(-0.008, 0.008)
		// Grounded stepped marble pedestal plinth.
		ms.primary.addBox(cx, 0.06, cz, pedSize*1.16, 0.12, pedSize*1.16)
		ms.trim.addBox(cx, 0.132, cz, pedSize*1.06, 0.024, pedSize*1.06)
		shaftH := pedTopH - 0.24
		if shaftH < 0.12 {
			shaftH = 0.12
		}
		ms.secondary.addBox(cx, 0.144+shaftH*0.5, cz, pedSize*0.86, shaftH, pedSize*0.86)
		// Recessed dark verde marble side panels on pedestal shaft.
		ms.inlay.addBox(cx, 0.144+shaftH*0.5, cz, pedSize*0.89, shaftH*0.64, pedSize*0.52)
		ms.inlay.addBox(cx, 0.144+shaftH*0.5, cz, pedSize*0.52, shaftH*0.64, pedSize*0.89)
		// Pedestal capital.
		capY := 0.144 + shaftH
		ms.trim.addBox(cx, capY+0.018, cz, pedSize*1.04, 0.036, pedSize*1.04)
		ms.primary.addBox(cx, capY+0.066, cz, pedSize*1.12, 0.06, pedSize*1.12)

		// Lathe-turned gilded brass classical urn finial.
		urnBaseY := capY + 0.096
		urnR := pedSize * 0.42
		urnProf := [][2]float64{
			{urnR * 0.62, urnBaseY},
			{urnR * 0.56, urnBaseY + urnH*0.08},
			{urnR * 0.30, urnBaseY + urnH*0.22},
			{urnR * 0.88, urnBaseY + urnH*0.52},
			{urnR * 0.94, urnBaseY + urnH*0.68},
			{urnR * 0.62, urnBaseY + urnH*0.84},
			{urnR * 0.82, urnBaseY + urnH*0.98},
			{urnR * 0.64, urnBaseY + urnH*0.98},
			{urnR * 0.52, urnBaseY + urnH*0.82},
		}
		ms.trim.addLathe(cx, cz, urnProf, 14, 0, true, false)

		// Twin gilded scroll side handles on each urn.
		for _, hx := range []float64{-1, 1} {
			ms.trim.addBox(cx+hx*urnR*0.92, urnBaseY+urnH*0.66, cz, urnR*0.24, urnH*0.26, urnR*0.14)
		}

		// Warm glowing flame crown nestled inside the urn chalice.
		flameY := urnBaseY + urnH*0.86
		flameH := urnH * 0.34
		flameProf := [][2]float64{
			{urnR * 0.48, flameY},
			{urnR * 0.42, flameY + flameH*0.35},
			{urnR * 0.22, flameY + flameH*0.72},
			{0.002, flameY + flameH},
		}
		ms.emissivePrimary.addLathe(cx+jitter, cz+jitter, flameProf, 10, rng.rangeFloat(0, math.Pi), true, false)
		ms.emissiveSecondary.addSphere(cx, flameY+flameH*0.22, cz, urnR*0.30, 6, 8)
	}
}

// mdaisBuildArcane constructs an octagonal carved dark-basalt ritual dais inlaid with
// concentric glowing cyan rune rings, 4 tall iron fire braziers, and carved monolith corner markers.
func mdaisBuildArcane(ms *mdaisMeshes, opts mdaisOptions, rng *mdaisRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	steps := opts.Steps

	rxOuter := W * 0.5
	rzOuter := D * 0.5
	deckH := H * 0.44
	stepH := deckH / float64(steps)
	sides := 8
	angOff := math.Pi / 8.0 // flat edges aligned with cardinal axes (+Z front)

	// Stepped octagonal basalt tiers with carved bevels and oxidized bronze vertex clamps.
	rxTop := rxOuter
	rzTop := rzOuter
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(steps)
		scale := 1.0 - t*0.24
		rx := rxOuter * scale
		rz := rzOuter * scale
		yBase := float64(i) * stepH
		nosingH := math.Min(stepH*0.28, 0.075)
		riserH := stepH - nosingH

		// Carved dark basalt riser core.
		ms.primary.addPolyPrism(0, yBase, 0, rx*0.985, rz*0.985, rx*0.965, rz*0.965, riserH, sides, angOff, true, true)
		// Slightly overhanging weathered slate cap slab.
		ms.secondary.addPolyPrism(0, yBase+riserH, 0, rx*1.005, rz*1.005, rx*0.99, rz*0.99, nosingH, sides, angOff, true, true)

		// Oxidized bronze corner clamps at the 8 octagon vertices.
		for k := 0; k < sides; k++ {
			a := angOff + float64(k)*2.0*math.Pi/float64(sides)
			vx := math.Cos(a) * rx * 0.995
			vz := math.Sin(a) * rz * 0.995
			ms.accent.addYawBox(vx, yBase+stepH*0.5, vz, 0.10, stepH*0.88, 0.08, -a)
		}

		if i == steps-1 {
			rxTop = rx * 0.96
			rzTop = rz * 0.96
		}
	}

	// Front carved stone approach steps (+Z) integrated into the stepped octagon.
	stairW := W * 0.26
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(steps)
		scale := 1.0 - t*0.24
		zEdge := rzOuter*scale*math.Cos(angOff) + 0.08
		yBase := float64(i) * stepH
		ms.primary.addBox(0, yBase+stepH*0.5, zEdge+0.10, stairW, stepH, 0.26)
		ms.secondary.addBox(0, yBase+stepH-0.025, zEdge+0.12, stairW+0.04, 0.05, 0.28)
	}

	// Central dark ritual inlay circle & concentric glowing cyan rune rings on top deck.
	runeRx := rxTop * 0.72
	runeRz := rzTop * 0.72
	ms.inlay.addPolyPrism(0, deckH, 0, runeRx*1.04, runeRz*1.04, runeRx*1.04, runeRz*1.04, 0.012, 24, 0, false, true)

	// 3 concentric glowing cyan rune rings.
	ringRadii := [][2]float64{
		{0.92, 0.98},
		{0.62, 0.68},
		{0.30, 0.36},
	}
	for _, rr := range ringRadii {
		ms.emissivePrimary.addRing(0, deckH, 0, runeRx*rr[0], runeRz*rr[0], runeRx*rr[1], runeRz*rr[1], 0.019, 24, 0)
	}

	// 8 radial glowing rune spokes + carved arcane glyph bars & bronze anchor bosses.
	rotJitter := rng.rangeFloat(-0.04, 0.04)
	for i := 0; i < 8; i++ {
		a := float64(i)*math.Pi/4.0 + rotJitter
		ca, sa := math.Cos(a), math.Sin(a)
		rMid := 0.64
		px := ca * runeRx * rMid
		pz := sa * runeRz * rMid
		spokeLen := math.Hypot(ca*runeRx, sa*runeRz) * 0.60
		ms.emissivePrimary.addYawBox(px, deckH+0.014, pz, spokeLen, 0.012, 0.042, -a)

		// Mid-ring arcane cross-glyph bar.
		gx := ca * runeRx * 0.79
		gz := sa * runeRz * 0.79
		ms.emissivePrimary.addYawBox(gx, deckH+0.016, gz, 0.042, 0.014, 0.20, -a)

		// Bronze ritual node boss at outer ring intersection.
		bx := ca * runeRx * 0.95
		bz := sa * runeRz * 0.95
		ms.accent.addCylinder(bx, deckH, bz, 0.065, 0.052, 0.032, 8, false, true)
	}

	// Central elevated arcane focus seal.
	ms.secondary.addPolyPrism(0, deckH, 0, runeRx*0.24, runeRz*0.24, runeRx*0.20, runeRz*0.20, 0.045, 8, angOff, false, true)
	ms.emissivePrimary.addPolyPrism(0, deckH+0.045, 0, runeRx*0.14, runeRz*0.14, runeRx*0.11, runeRz*0.11, 0.018, 8, angOff, false, true)

	// 4 tall iron fire braziers placed at the 4 diagonal corners of the upper deck.
	brazierH := (H - deckH) * 0.92
	if brazierH < 0.55 {
		brazierH = 0.55
	}
	brazierAngles := [4]float64{
		math.Pi * 0.25,
		math.Pi * 0.75,
		math.Pi * 1.25,
		math.Pi * 1.75,
	}
	for _, a := range brazierAngles {
		bx := math.Cos(a) * rxTop * 0.78
		bz := math.Sin(a) * rzTop * 0.78
		mdaisAddArcaneBrazier(ms, bx, deckH, bz, brazierH, rng)
	}

	// 4 carved dark-basalt monolith corner markers anchored on the outer flanks (grounded at y = 0).
	monoH := H * 1.0
	monoW := math.Min(W, D) * 0.085
	monoAngles := [4]float64{
		math.Pi * 0.14,
		math.Pi * 0.86,
		math.Pi * 1.16,
		math.Pi * 1.84,
	}
	for _, a := range monoAngles {
		mx := math.Cos(a) * rxOuter * 0.96
		mz := math.Sin(a) * rzOuter * 0.96
		mh := monoH * rng.rangeFloat(0.92, 1.02)
		yaw := -a + math.Pi*0.5

		// Grounded basalt footing.
		ms.primary.addYawBox(mx, 0.10, mz, monoW*1.35, 0.20, monoW*1.15, yaw)
		// Tapered carved monolith shaft.
		ms.secondary.addPolyPrism(mx, 0.20, mz, monoW*0.62, monoW*0.52, monoW*0.36, monoW*0.30, mh-0.36, 4, a+math.Pi*0.25, true, true)
		// Pyramidal monolith apex.
		ms.primary.addPolyPrism(mx, mh-0.16, mz, monoW*0.36, monoW*0.30, 0.01, 0.01, 0.16, 4, a+math.Pi*0.25, true, true)
		// Bronze collar band near top.
		ms.accent.addYawBox(mx, mh-0.22, mz, monoW*0.84, 0.055, monoW*0.72, yaw)

		// Inward-facing glowing cyan rune strip carved into the monolith face.
		inX := -math.Cos(a)
		inZ := -math.Sin(a)
		rxPos := mx + inX*monoW*0.42
		rzPos := mz + inZ*monoW*0.42
		ms.emissivePrimary.addYawBox(rxPos, deckH+(mh-deckH)*0.48, rzPos, 0.036, (mh-deckH)*0.56, 0.036, yaw)
	}
}

func mdaisAddArcaneBrazier(ms *mdaisMeshes, x, yBase, z, totalH float64, rng *mdaisRNG) {
	bowlR := math.Min(totalH*0.26, 0.30)
	standH := totalH * 0.62
	bowlH := totalH * 0.22

	// Basalt plinth pad on deck.
	ms.primary.addPolyPrism(x, yBase, z, bowlR*1.05, bowlR*1.05, bowlR*0.92, bowlR*0.92, 0.07, 8, math.Pi/8.0, true, true)
	y0 := yBase + 0.07

	// 4 forged wrought-iron legs sloping inward then flaring out to support the bowl.
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(a), math.Sin(a)
		foot := mdaisVec3{x + ca*bowlR*0.82, y0, z + sa*bowlR*0.82}
		waist := mdaisVec3{x + ca*bowlR*0.34, y0 + standH*0.58, z + sa*bowlR*0.34}
		rim := mdaisVec3{x + ca*bowlR*0.94, y0 + standH, z + sa*bowlR*0.94}
		ms.trim.addBeam(foot, waist, 0.038, 0.038)
		ms.trim.addBeam(waist, rim, 0.034, 0.034)
	}

	// Forged iron structural rings around legs.
	ms.trim.addRing(x, y0+standH*0.54, z, bowlR*0.28, bowlR*0.28, bowlR*0.42, bowlR*0.42, 0.04, 12, 0)
	ms.accent.addRing(x, y0+standH*0.94, z, bowlR*0.86, bowlR*0.86, bowlR*1.02, bowlR*1.02, 0.045, 12, 0)

	// Lathe-turned iron fire bowl.
	bowlY := y0 + standH - bowlH*0.25
	bowlProf := [][2]float64{
		{0.002, bowlY},
		{bowlR * 0.54, bowlY + bowlH*0.22},
		{bowlR * 0.94, bowlY + bowlH*0.65},
		{bowlR * 1.06, bowlY + bowlH},
		{bowlR * 0.92, bowlY + bowlH},
		{bowlR * 0.62, bowlY + bowlH*0.50},
	}
	ms.trim.addLathe(x, z, bowlProf, 12, 0, false, false)

	// Charred ember bed inside bowl.
	emberY := bowlY + bowlH*0.72
	ms.inlay.addCylinder(x, emberY, z, bowlR*0.78, bowlR*0.72, 0.06, 10, true, true)

	// Layered sculpted fire flames rising from the ember bed.
	flameBaseY := emberY + 0.04
	flameH := totalH * 0.30
	mainProf := [][2]float64{
		{bowlR * 0.56, flameBaseY},
		{bowlR * 0.44, flameBaseY + flameH*0.35},
		{bowlR * 0.22, flameBaseY + flameH*0.72},
		{0.002, flameBaseY + flameH},
	}
	ms.emissiveSecondary.addLathe(x, z, mainProf, 8, rng.rangeFloat(0, math.Pi), true, false)

	for i := 0; i < 3; i++ {
		fa := float64(i)*2.0*math.Pi/3.0 + rng.rangeFloat(-0.2, 0.2)
		fx := x + math.Cos(fa)*bowlR*0.30
		fz := z + math.Sin(fa)*bowlR*0.30
		sh := flameH * rng.rangeFloat(0.58, 0.80)
		subProf := [][2]float64{
			{bowlR * 0.26, flameBaseY},
			{bowlR * 0.16, flameBaseY + sh*0.50},
			{0.002, flameBaseY + sh},
		}
		ms.emissiveSecondary.addLathe(fx, fz, subProf, 6, fa, true, false)
	}
}

// mdaisBuildScifi constructs an octagonal brushed-titanium command-deck dais with sloped
// hazard-striped access ramps, recessed glowing cyan perimeter LED edge-strips, flanking
// tactical bollards, and a central holographic emitter lens.
func mdaisBuildScifi(ms *mdaisMeshes, opts mdaisOptions, rng *mdaisRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	steps := opts.Steps

	rxOuter := W * 0.5
	rzOuter := D * 0.5
	deckH := H * 0.46
	stepH := deckH / float64(steps)
	sides := 8
	angOff := math.Pi / 8.0

	rxTop := rxOuter
	rzTop := rzOuter

	// Stepped octagonal brushed-titanium deck tiers with recessed glowing cyan LED edge-strips.
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(steps)
		scale := 1.0 - t*0.22
		rx := rxOuter * scale
		rz := rzOuter * scale
		yBase := float64(i) * stepH
		ledH := math.Min(stepH*0.14, 0.032)
		capH := math.Min(stepH*0.24, 0.060)
		riserH := stepH - capH - ledH

		// Dark gunmetal recessed bulkhead riser.
		ms.secondary.addPolyPrism(0, yBase, 0, rx*0.97, rz*0.97, rx*0.96, rz*0.96, riserH, sides, angOff, true, true)
		// Recessed glowing cyan perimeter LED strip tucked beneath the deck overhang.
		ms.emissivePrimary.addRing(0, yBase+riserH, 0, rx*0.94, rz*0.94, rx*0.985, rz*0.985, ledH, sides, angOff)
		// Chamfered brushed-titanium deck armor overhang.
		ms.primary.addPolyPrism(0, yBase+riserH+ledH, 0, rx*1.005, rz*1.005, rx*0.99, rz*0.99, capH, sides, angOff, true, true)

		// Machined chrome corner armor brackets on the 8 vertices.
		for k := 0; k < sides; k++ {
			a := angOff + float64(k)*2.0*math.Pi/float64(sides)
			vx := math.Cos(a) * rx * 0.995
			vz := math.Sin(a) * rz * 0.995
			ms.trim.addYawBox(vx, yBase+stepH*0.5, vz, 0.11, stepH*0.92, 0.075, -a)
		}

		if i == steps-1 {
			rxTop = rx * 0.96
			rzTop = rz * 0.96
		}
	}

	// Sloped hazard-striped access ramps on front (+Z) and rear (-Z) cardinal faces.
	rampW := math.Min(W*0.30, rxTop*1.15)
	rampStartZ := rzOuter * math.Cos(angOff) * 1.12
	rampEndZ := rzTop * math.Cos(angOff) * 0.94
	for _, dir := range []float64{1, -1} {
		z0 := dir * rampStartZ
		z1 := dir * rampEndZ
		// Main gunmetal ramp wedge.
		ms.secondary.addRampWedge(0, z0, 0, z1, 0, deckH, rampW)

		// Anti-slip chrome tread ribs up the ramp deck.
		ribCount := steps*2 + 2
		for r := 1; r < ribCount; r++ {
			ft := float64(r) / float64(ribCount)
			rz := z0 + (z1-z0)*ft
			ry := deckH * ft
			ms.trim.addBox(0, ry+0.012, rz, rampW*0.86, 0.018, 0.04)
		}

		// Flanking ramp side-curbs with alternating safety hazard-yellow & dark-gunmetal stripes.
		curbW := 0.12
		stripeCount := steps*2 + 2
		segLen := math.Abs(z1-z0) / float64(stripeCount)
		for _, sx := range []float64{-1, 1} {
			cx := sx * (rampW*0.5 + curbW*0.5)
			// Base brushed-titanium curb wedge.
			ms.primary.addRampWedge(cx, z0, cx, z1, 0, deckH+0.06, curbW)
			// Alternating hazard-yellow / gunmetal caution blocks along the top edge of the curb.
			for k := 0; k < stripeCount; k++ {
				ft0 := (float64(k) + 0.5) / float64(stripeCount)
				sz := z0 + (z1-z0)*ft0
				sy := (deckH + 0.06) * ft0
				target := ms.accent
				if k%2 == 1 {
					target = ms.secondary
				}
				target.addBox(cx, sy+0.032, sz, curbW*1.06, 0.036, segLen*0.92)
			}
		}
	}

	// Top command-deck floor paneling: gunmetal grate sectors + radial conduit channels.
	ms.secondary.addPolyPrism(0, deckH, 0, rxTop*0.88, rzTop*0.88, rxTop*0.88, rzTop*0.88, 0.014, sides, angOff, false, true)
	for i := 0; i < 4; i++ {
		a := float64(i) * math.Pi / 4.0
		ms.inlay.addYawBox(0, deckH+0.016, 0, rxTop*1.65, 0.012, 0.075, a)
	}

	// Central holographic emitter lens assembly.
	lensRx := rxTop * 0.34
	lensRz := rzTop * 0.34
	// Outer machined chrome aperture collar.
	ms.trim.addRing(0, deckH, 0, lensRx*0.84, lensRz*0.84, lensRx*1.04, lensRz*1.04, 0.055, 16, angOff)
	// Dark smoked optical glass emitter well.
	ms.inlay.addPolyPrism(0, deckH, 0, lensRx*0.84, lensRz*0.84, lensRx*0.84, lensRz*0.84, 0.036, 16, angOff, false, true)
	// Concentric glowing cyan LED emitter rings inside the well.
	ms.emissivePrimary.addRing(0, deckH+0.036, 0, lensRx*0.66, lensRz*0.66, lensRx*0.76, lensRz*0.76, 0.016, 16, angOff)
	ms.emissivePrimary.addRing(0, deckH+0.036, 0, lensRx*0.34, lensRz*0.34, lensRx*0.44, lensRz*0.44, 0.018, 16, angOff)
	// Central glowing holographic projector core dome.
	coreR := math.Min(lensRx, lensRz) * 0.24
	ms.emissiveSecondary.addSphere(0, deckH+0.042, 0, coreR, 8, 12)

	// 8 radial emitter projector fins around the chrome collar.
	for i := 0; i < 8; i++ {
		a := float64(i)*math.Pi/4.0 + angOff
		fx := math.Cos(a) * lensRx * 0.98
		fz := math.Sin(a) * lensRz * 0.98
		ms.primary.addYawBox(fx, deckH+0.065, fz, 0.14, 0.09, 0.065, -a)
		ms.emissivePrimary.addYawBox(math.Cos(a)*lensRx*0.89, deckH+0.072, math.Sin(a)*lensRz*0.89, 0.05, 0.032, 0.04, -a)
	}

	// Floating holographic briefing ring & tactical reticle suspended above the emitter lens.
	holoY := deckH + (H-deckH)*0.68
	holoRx := lensRx * 0.82
	holoRz := lensRz * 0.82
	ms.emissiveSecondary.addRing(0, holoY, 0, holoRx*0.92, holoRz*0.92, holoRx, holoRz, 0.022, 24, 0)
	ms.emissivePrimary.addRing(0, holoY+0.08, 0, holoRx*0.52, holoRz*0.52, holoRx*0.58, holoRz*0.58, 0.016, 20, rng.rangeFloat(0, 0.5))

	// 4 flanking diagonal tactical corner bollards / holo-pylons & perimeter side guardrails.
	pylonH := H - deckH
	if pylonH < 0.45 {
		pylonH = 0.45
	}
	pylonAngles := [4]float64{
		math.Pi * 0.25,
		math.Pi * 0.75,
		math.Pi * 1.25,
		math.Pi * 1.75,
	}
	pylonPos := make([]mdaisVec3, 4)
	for i, a := range pylonAngles {
		px := math.Cos(a) * rxTop * 0.82
		pz := math.Sin(a) * rzTop * 0.82
		pylonPos[i] = mdaisVec3{px, deckH, pz}
		yaw := -a + math.Pi*0.5

		// Hazard-striped pylon base footing.
		ms.accent.addYawBox(px, deckH+0.035, pz, 0.28, 0.07, 0.24, yaw)
		// Brushed-titanium tactical bollard housing.
		ms.primary.addYawBox(px, deckH+0.07+pylonH*0.38, pz, 0.22, pylonH*0.76, 0.18, yaw)
		// Gunmetal recessed side armor.
		ms.secondary.addYawBox(px, deckH+0.07+pylonH*0.38, pz, 0.24, pylonH*0.54, 0.11, yaw)
		// Chrome emitter cap head.
		ms.trim.addYawBox(px, deckH+0.07+pylonH*0.80, pz, 0.25, pylonH*0.14, 0.22, yaw)

		// Inward-facing glowing cyan status LED strip.
		inX, inZ := -math.Cos(a), -math.Sin(a)
		ms.emissivePrimary.addYawBox(px+inX*0.095, deckH+0.07+pylonH*0.42, pz+inZ*0.095, 0.04, pylonH*0.58, 0.035, yaw)
	}

	// Side perimeter guardrails connecting left (1-2) and right (0-3) corner bollards.
	railPairs := [2][2]int{{0, 3}, {1, 2}}
	for _, pair := range railPairs {
		a := pylonPos[pair[0]]
		b := pylonPos[pair[1]]
		ms.trim.addBeam(mdaisVec3{a.x, deckH + pylonH*0.58, a.z}, mdaisVec3{b.x, deckH + pylonH*0.58, b.z}, 0.042, 0.042)
		ms.secondary.addBeam(mdaisVec3{a.x, deckH + pylonH*0.30, a.z}, mdaisVec3{b.x, deckH + pylonH*0.30, b.z}, 0.032, 0.032)
	}
}

func mdaisCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mdaisBuild(opts mdaisOptions) (*scenemodel.Built, mdaisReport, error) {
	rng := mdaisNewRNG(opts.Seed)
	ms := mdaisNewMeshes()

	switch opts.Style {
	case "royal":
		mdaisBuildRoyal(ms, opts, rng)
	case "arcane":
		mdaisBuildArcane(ms, opts, rng)
	case "scifi":
		mdaisBuildScifi(ms, opts, rng)
	default:
		return nil, mdaisReport{}, fmt.Errorf("gen mesh dais: unknown style %q", opts.Style)
	}

	// Ground the entire assembly so BoundsMin.Y == 0.
	minY := math.Inf(1)
	for _, sm := range ms.all() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range ms.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	mats := mdaisBuildMaterials(opts)
	type mdaisGroup struct {
		mesh *mdaisSubmesh
		mat  scenemodel.Material
	}
	groups := []mdaisGroup{
		{ms.primary, mats[0]},
		{ms.secondary, mats[1]},
		{ms.trim, mats[2]},
		{ms.accent, mats[3]},
		{ms.inlay, mats[4]},
		{ms.emissivePrimary, mats[5]},
		{ms.emissiveSecondary, mats[6]},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	matNames := make([]string, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 || len(g.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   authorwinding.FaceOutward(g.mesh.positions, g.mesh.normals, g.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("dais")
	if err := root.AddChild(node); err != nil {
		return nil, mdaisReport{}, fmt.Errorf("gen mesh dais: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dais": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dais",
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

	rep := mdaisReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Steps:     opts.Steps,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdaisCleanVec3(bMin),
		BoundsMax: mdaisCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdaisWriteGLB(outPath string, opts mdaisOptions) (mdaisReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdaisReport{}, errors.New("gen mesh dais: output path is required")
	}

	built, rep, err := mdaisBuild(opts)
	if err != nil {
		return mdaisReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdaisReport{}, fmt.Errorf("gen mesh dais: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mdaisReport{}, fmt.Errorf("gen mesh dais: mkdir: %w", err)
	}
	tmp, err := atomicfile.CreateTemp(dir, ".meshdais-*.tmp")
	if err != nil {
		return mdaisReport{}, fmt.Errorf("gen mesh dais: temp file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(glbBytes); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return mdaisReport{}, fmt.Errorf("gen mesh dais: write %s: %w", outPath, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return mdaisReport{}, fmt.Errorf("gen mesh dais: close %s: %w", outPath, err)
	}
	if err := os.Rename(tmpName, outPath); err != nil {
		_ = os.Remove(tmpName)
		return mdaisReport{}, fmt.Errorf("gen mesh dais: rename %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
