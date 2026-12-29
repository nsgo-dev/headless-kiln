package meshi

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	micbkDefaultStyle   = "research"
	micbkDefaultWidth   = 20.0
	micbkDefaultDepth   = 96.0
	micbkDefaultHeight  = 32.0
	micbkDefaultHelipad = true
	micbkDefaultLit     = true
	micbkDefaultSeed    = int64(1)
	micbkEps            = 1e-9
)

var MeshicebreakerCommand = &clikit.Command{
	Name:    "meshicebreaker",
	Summary: "Generate a procedural polar research icebreaker, nuclear Arctic heavy icebreaker, or coast-guard ice cutter GLB",
	Define:  micbkDefine,
}

type micbkOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Helipad bool
	Lit     bool
	Seed    int64
}

type micbkReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Helipad     bool       `json:"helipad"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type micbkResult struct {
	clikit.Result
	micbkReport
}

func micbkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		helipad bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", micbkDefaultStyle, "icebreaker `style`: research, nuclear, or cutter")
	fs.Float64Var(&width, "width", micbkDefaultWidth, "hull beam width in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", micbkDefaultDepth, "overall hull length in `metres` (> 0)")
	fs.Float64Var(&height, "height", micbkDefaultHeight, "overall vessel height from keel to masthead in `metres` (> 0)")
	fs.BoolVar(&helipad, "helipad", micbkDefaultHelipad, "include aft helicopter deck with markings and safety netting")
	fs.BoolVar(&lit, "lit", micbkDefaultLit, "illuminate bridge windows, searchlights, and mast navigation beacons")
	fs.Int64Var(&seed, "seed", micbkDefaultSeed, "deterministic detail variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh icebreaker takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh icebreaker needs -o <output.glb>")
		}
		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "research", "nuclear", "cutter":
		default:
			return clikit.Usagef("-style must be research, nuclear, or cutter, got %q", style)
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

		opts := micbkOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Helipad: helipad,
			Lit:     lit,
			Seed:    seed,
		}

		rep, err := micbkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := micbkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshicebreaker"},
			micbkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s icebreaker, %.2gm x %.2gm x %.2gm, helipad=%t, lit=%t, %d mats, %d verts, %d tris)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Helipad, rep.Lit,
				rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type micbkMatID int

const (
	micbkMatHullLower micbkMatID = iota
	micbkMatHullUpper
	micbkMatAccent
	micbkMatDeck
	micbkMatSuperstructure
	micbkMatDarkSteel
	micbkMatGlass
	micbkMatHelipad
	micbkMatMarking
	micbkMatLightWarm
	micbkMatLightNav
	micbkMatCount
)

type micbkMatSpec struct {
	name      string
	color     math3d.Vec4
	roughness float64
	metallic  float64
	emissive  math3d.Vec3
}

func micbkMaterials(style string, lit bool) [micbkMatCount]micbkMatSpec {
	hullLower := math3d.Vec4{X: 0.14, Y: 0.055, Z: 0.055, W: 1}
	hullUpper := math3d.Vec4{X: 0.68, Y: 0.09, Z: 0.11, W: 1} // polar research crimson
	accent := math3d.Vec4{X: 0.94, Y: 0.34, Z: 0.05, W: 1}    // international safety orange
	deck := math3d.Vec4{X: 0.18, Y: 0.25, Z: 0.22, W: 1}      // non-slip polar green-slate steel
	super := math3d.Vec4{X: 0.91, Y: 0.93, Z: 0.95, W: 1}     // marine white

	switch style {
	case "nuclear":
		hullLower = math3d.Vec4{X: 0.26, Y: 0.07, Z: 0.06, W: 1}
		hullUpper = math3d.Vec4{X: 0.08, Y: 0.09, Z: 0.11, W: 1} // Arctic heavy black
		accent = math3d.Vec4{X: 0.96, Y: 0.31, Z: 0.04, W: 1}    // nuclear Arctic orange
		deck = math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.26, W: 1}
		super = math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.92, W: 1}
	case "cutter":
		hullLower = math3d.Vec4{X: 0.16, Y: 0.06, Z: 0.06, W: 1}
		hullUpper = math3d.Vec4{X: 0.92, Y: 0.94, Z: 0.96, W: 1} // coast-guard white hull
		accent = math3d.Vec4{X: 0.95, Y: 0.24, Z: 0.06, W: 1}    // high-vis coast-guard stripe orange-red
		deck = math3d.Vec4{X: 0.23, Y: 0.27, Z: 0.31, W: 1}
		super = math3d.Vec4{X: 0.94, Y: 0.95, Z: 0.97, W: 1}
	}

	warmColor := math3d.Vec4{X: 0.10, Y: 0.14, Z: 0.19, W: 1}
	warmEmissive := math3d.Vec3{}
	navColor := math3d.Vec4{X: 0.22, Y: 0.07, Z: 0.07, W: 1}
	navEmissive := math3d.Vec3{}
	if lit {
		warmColor = math3d.Vec4{X: 1.0, Y: 0.86, Z: 0.56, W: 1}
		warmEmissive = math3d.Vec3{X: 2.9, Y: 2.1, Z: 1.1}
		navColor = math3d.Vec4{X: 1.0, Y: 0.24, Z: 0.12, W: 1}
		navEmissive = math3d.Vec3{X: 3.4, Y: 0.55, Z: 0.22}
	}

	return [micbkMatCount]micbkMatSpec{
		micbkMatHullLower: {
			name:      "anti_fouling_hull",
			color:     hullLower,
			roughness: 0.64,
			metallic:  0.32,
		},
		micbkMatHullUpper: {
			name:      "icebreaker_hull",
			color:     hullUpper,
			roughness: 0.46,
			metallic:  0.28,
		},
		micbkMatAccent: {
			name:      "safety_orange",
			color:     accent,
			roughness: 0.42,
			metallic:  0.16,
		},
		micbkMatDeck: {
			name:      "steel_deck",
			color:     deck,
			roughness: 0.78,
			metallic:  0.24,
		},
		micbkMatSuperstructure: {
			name:      "superstructure_white",
			color:     super,
			roughness: 0.48,
			metallic:  0.14,
		},
		micbkMatDarkSteel: {
			name:      "dark_marine_steel",
			color:     math3d.Vec4{X: 0.13, Y: 0.15, Z: 0.17, W: 1},
			roughness: 0.44,
			metallic:  0.78,
		},
		micbkMatGlass: {
			name:      "bridge_glazing",
			color:     math3d.Vec4{X: 0.07, Y: 0.13, Z: 0.19, W: 1},
			roughness: 0.12,
			metallic:  0.22,
		},
		micbkMatHelipad: {
			name:      "helipad_surface",
			color:     math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.20, W: 1},
			roughness: 0.86,
			metallic:  0.08,
		},
		micbkMatMarking: {
			name:      "deck_marking",
			color:     math3d.Vec4{X: 0.96, Y: 0.82, Z: 0.16, W: 1},
			roughness: 0.56,
			metallic:  0.04,
		},
		micbkMatLightWarm: {
			name:      "bridge_and_searchlight",
			color:     warmColor,
			roughness: 0.18,
			metallic:  0.05,
			emissive:  warmEmissive,
		},
		micbkMatLightNav: {
			name:      "nav_beacon",
			color:     navColor,
			roughness: 0.20,
			metallic:  0.05,
			emissive:  navEmissive,
		},
	}
}

// micbkRNG is a deterministic splitmix64 PRNG for repeatable detail placement.
type micbkRNG struct {
	state uint64
}

func micbkNewRNG(seed int64) *micbkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &micbkRNG{state: s}
}

func (r *micbkRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *micbkRNG) nextFloat() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *micbkRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextFloat()
}

type micbkVec3 struct {
	X, Y, Z float64
}

func micbkV(x, y, z float64) micbkVec3 { return micbkVec3{X: x, Y: y, Z: z} }

func micbkAdd(a, b micbkVec3) micbkVec3 { return micbkVec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func micbkSub(a, b micbkVec3) micbkVec3 { return micbkVec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func micbkMul(a micbkVec3, s float64) micbkVec3 {
	return micbkVec3{a.X * s, a.Y * s, a.Z * s}
}
func micbkDot(a, b micbkVec3) float64 { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func micbkCross(a, b micbkVec3) micbkVec3 {
	return micbkVec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}
func micbkLen(a micbkVec3) float64 { return math.Sqrt(micbkDot(a, a)) }
func micbkNorm(a micbkVec3) micbkVec3 {
	l := micbkLen(a)
	if l < micbkEps {
		return micbkVec3{0, 1, 0}
	}
	return micbkMul(a, 1.0/l)
}

func micbkClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func micbkLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

type micbkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type micbkBuilder struct {
	sub [micbkMatCount]micbkSubmesh
	rng *micbkRNG
}

func micbkNewBuilder(seed int64) *micbkBuilder {
	return &micbkBuilder{rng: micbkNewRNG(seed)}
}

func (b *micbkBuilder) addVertex(mat micbkMatID, pos, norm micbkVec3, u, v float64) uint32 {
	n := micbkNorm(norm)
	sm := &b.sub[mat]
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(pos.X), Y: float32(pos.Y), Z: float32(pos.Z)})
	sm.normals = append(sm.normals, math3d.Vec3{X: float32(n.X), Y: float32(n.Y), Z: float32(n.Z)})
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *micbkBuilder) addTriIdx(mat micbkMatID, i0, i1, i2 uint32) {
	sm := &b.sub[mat]
	sm.indices = append(sm.indices, i0, i1, i2)
}

func (b *micbkBuilder) addTri(mat micbkMatID, p0, p1, p2 micbkVec3) {
	n := micbkCross(micbkSub(p1, p0), micbkSub(p2, p0))
	if micbkLen(n) < 1e-10 {
		return
	}
	n = micbkNorm(n)
	i0 := b.addVertex(mat, p0, n, 0, 0)
	i1 := b.addVertex(mat, p1, n, 1, 0)
	i2 := b.addVertex(mat, p2, n, 0.5, 1)
	b.addTriIdx(mat, i0, i1, i2)
}

func (b *micbkBuilder) addQuad(mat micbkMatID, p0, p1, p2, p3 micbkVec3, uScale, vScale float64) {
	e1 := micbkSub(p1, p0)
	e2 := micbkSub(p2, p0)
	n := micbkCross(e1, e2)
	if micbkLen(n) < 1e-10 {
		n = micbkCross(micbkSub(p2, p0), micbkSub(p3, p0))
		if micbkLen(n) < 1e-10 {
			return
		}
	}
	n = micbkNorm(n)
	i0 := b.addVertex(mat, p0, n, 0, 0)
	i1 := b.addVertex(mat, p1, n, uScale, 0)
	i2 := b.addVertex(mat, p2, n, uScale, vScale)
	i3 := b.addVertex(mat, p3, n, 0, vScale)
	b.addTriIdx(mat, i0, i1, i2)
	b.addTriIdx(mat, i0, i2, i3)
}

func (b *micbkBuilder) addBox(mat micbkMatID, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	b.addQuad(mat, micbkV(x0, y0, z1), micbkV(x1, y0, z1), micbkV(x1, y1, z1), micbkV(x0, y1, z1), sx, sy) // +Z
	b.addQuad(mat, micbkV(x1, y0, z0), micbkV(x0, y0, z0), micbkV(x0, y1, z0), micbkV(x1, y1, z0), sx, sy) // -Z
	b.addQuad(mat, micbkV(x1, y0, z1), micbkV(x1, y0, z0), micbkV(x1, y1, z0), micbkV(x1, y1, z1), sz, sy) // +X
	b.addQuad(mat, micbkV(x0, y0, z0), micbkV(x0, y0, z1), micbkV(x0, y1, z1), micbkV(x0, y1, z0), sz, sy) // -X
	b.addQuad(mat, micbkV(x0, y1, z1), micbkV(x1, y1, z1), micbkV(x1, y1, z0), micbkV(x0, y1, z0), sx, sz) // +Y
	b.addQuad(mat, micbkV(x0, y0, z0), micbkV(x1, y0, z0), micbkV(x1, y0, z1), micbkV(x0, y0, z1), sx, sz) // -Y
}

func (b *micbkBuilder) addBoxYaw(mat micbkMatID, cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, s := math.Cos(yaw), math.Sin(yaw)
	xf := func(lx, ly, lz float64) micbkVec3 {
		return micbkV(cx+lx*c+lz*s, cy+ly, cz-lx*s+lz*c)
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	b.addQuad(mat, p001, p101, p111, p011, sx, sy)
	b.addQuad(mat, p100, p000, p010, p110, sx, sy)
	b.addQuad(mat, p101, p100, p110, p111, sz, sy)
	b.addQuad(mat, p000, p001, p011, p010, sz, sy)
	b.addQuad(mat, p011, p111, p110, p010, sx, sz)
	b.addQuad(mat, p000, p100, p101, p001, sx, sz)
}

// addTaperedBox creates a frustum box whose top face can be inset on X and Z.
func (b *micbkBuilder) addTaperedBox(mat micbkMatID, cx, y0, y1, cz, sx0, sz0, sx1, sz1, zTopShift float64) {
	if y1-y0 <= 1e-6 {
		return
	}
	hx0, hz0 := sx0*0.5, sz0*0.5
	hx1, hz1 := sx1*0.5, sz1*0.5
	cz1 := cz + zTopShift

	b00 := micbkV(cx-hx0, y0, cz-hz0)
	b10 := micbkV(cx+hx0, y0, cz-hz0)
	b11 := micbkV(cx+hx0, y0, cz+hz0)
	b01 := micbkV(cx-hx0, y0, cz+hz0)

	t00 := micbkV(cx-hx1, y1, cz1-hz1)
	t10 := micbkV(cx+hx1, y1, cz1-hz1)
	t11 := micbkV(cx+hx1, y1, cz1+hz1)
	t01 := micbkV(cx-hx1, y1, cz1+hz1)

	h := y1 - y0
	b.addQuad(mat, b01, b11, t11, t01, sx0, h)
	b.addQuad(mat, b10, b00, t00, t10, sx0, h)
	b.addQuad(mat, b11, b10, t10, t11, sz0, h)
	b.addQuad(mat, b00, b01, t01, t00, sz0, h)
	b.addQuad(mat, t01, t11, t10, t00, sx1, sz1)
	b.addQuad(mat, b00, b10, b11, b01, sx0, sz0)
}

func (b *micbkBuilder) addCylinder(mat micbkMatID, p0, p1 micbkVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := micbkSub(p1, p0)
	length := micbkLen(axis)
	if length < 1e-6 || (r0 < 1e-6 && r1 < 1e-6) || segs < 3 {
		return
	}
	dir := micbkMul(axis, 1.0/length)
	up := micbkV(0, 1, 0)
	if math.Abs(micbkDot(dir, up)) > 0.96 {
		up = micbkV(1, 0, 0)
	}
	u := micbkNorm(micbkCross(up, dir))
	v := micbkCross(dir, u)

	ring0 := make([]micbkVec3, segs)
	ring1 := make([]micbkVec3, segs)
	for i := range segs {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := micbkAdd(micbkMul(u, ca), micbkMul(v, sa))
		ring0[i] = micbkAdd(p0, micbkMul(rad, r0))
		ring1[i] = micbkAdd(p1, micbkMul(rad, r1))
	}

	for i := range segs {
		j := (i + 1) % segs
		if r0 > 1e-6 && r1 > 1e-6 {
			b.addQuad(mat, ring0[i], ring0[j], ring1[j], ring1[i], 1, length)
		} else if r0 > 1e-6 {
			b.addTri(mat, ring0[i], ring0[j], p1)
		} else {
			b.addTri(mat, p0, ring1[j], ring1[i])
		}
	}

	if cap0 && r0 > 1e-6 {
		negDir := micbkMul(dir, -1)
		centerIdx := b.addVertex(mat, p0, negDir, 0.5, 0.5)
		ringIdx := make([]uint32, segs)
		for i := range segs {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ringIdx[i] = b.addVertex(mat, ring0[i], negDir, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := range segs {
			j := (i + 1) % segs
			b.addTriIdx(mat, centerIdx, ringIdx[j], ringIdx[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		centerIdx := b.addVertex(mat, p1, dir, 0.5, 0.5)
		ringIdx := make([]uint32, segs)
		for i := range segs {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ringIdx[i] = b.addVertex(mat, ring1[i], dir, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := range segs {
			j := (i + 1) % segs
			b.addTriIdx(mat, centerIdx, ringIdx[i], ringIdx[j])
		}
	}
}

// addDome adds a full sphere (hemi=false) or upper hemisphere (hemi=true) centered at (cx, cy, cz).
func (b *micbkBuilder) addDome(mat micbkMatID, cx, cy, cz, rx, ry, rz float64, segs, rings int, hemi bool) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || segs < 4 || rings < 2 {
		return
	}
	phiStart := -math.Pi * 0.5
	if hemi {
		phiStart = 0
	}
	phiEnd := math.Pi * 0.5

	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := micbkLerp(phiStart, phiEnd, v)
		cp, sp := math.Cos(phi), math.Sin(phi)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2 * math.Pi * u
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*cp*ct
			py := cy + ry*sp
			pz := cz + rz*cp*st
			nx := (cp * ct) / rx
			ny := sp / ry
			nz := (cp * st) / rz
			row[s] = b.addVertex(mat, micbkV(px, py, pz), micbkV(nx, ny, nz), u, v)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i00 := grid[r][s]
			i10 := grid[r][s+1]
			i11 := grid[r+1][s+1]
			i01 := grid[r+1][s]
			b.addTriIdx(mat, i00, i11, i10)
			b.addTriIdx(mat, i00, i01, i11)
		}
	}
	if hemi {
		center := b.addVertex(mat, micbkV(cx, cy, cz), micbkV(0, -1, 0), 0.5, 0.5)
		ring := make([]uint32, segs)
		for s := range segs {
			theta := 2 * math.Pi * float64(s) / float64(segs)
			px := cx + rx*math.Cos(theta)
			pz := cz + rz*math.Sin(theta)
			ring[s] = b.addVertex(mat, micbkV(px, cy, pz), micbkV(0, -1, 0), 0.5+0.5*math.Cos(theta), 0.5+0.5*math.Sin(theta))
		}
		for s := range segs {
			ns := (s + 1) % segs
			b.addTriIdx(mat, center, ring[s], ring[ns])
		}
	}
}

func (b *micbkBuilder) addRingDisk(mat micbkMatID, cx, y, cz, rIn, rOut float64, segs int) {
	if rOut <= rIn+1e-6 || segs < 6 {
		return
	}
	n := micbkV(0, 1, 0)
	for i := range segs {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		p0 := micbkV(cx+rIn*c0, y, cz+rIn*s0)
		p1 := micbkV(cx+rOut*c0, y, cz+rOut*s0)
		p2 := micbkV(cx+rOut*c1, y, cz+rOut*s1)
		p3 := micbkV(cx+rIn*c1, y, cz+rIn*s1)
		i0 := b.addVertex(mat, p0, n, 0, 0)
		i1 := b.addVertex(mat, p1, n, 1, 0)
		i2 := b.addVertex(mat, p2, n, 1, 1)
		i3 := b.addVertex(mat, p3, n, 0, 1)
		b.addTriIdx(mat, i0, i2, i1)
		b.addTriIdx(mat, i0, i3, i2)
	}
}

// micbkHullProfile returns half-beam, keel Y, and deck Y for normalized station t in [0, 1] (0=stern, 1=bow).
func micbkHullProfile(t, halfBeam, hullTopY float64, style string) (beam, keelY, deckY float64) {
	// Heavy icebreaker fullness: broad midship, rounded stern, bluff spoon bow.
	if t < 0.22 {
		u := t / 0.22
		beam = halfBeam * (0.64 + 0.36*math.Sin(u*math.Pi*0.5))
	} else if t <= 0.66 {
		beam = halfBeam
	} else {
		u := (t - 0.66) / 0.34
		// Bluff polar bow that narrows cleanly to a rounded ice-crushing stem.
		beam = halfBeam * math.Pow(math.Max(0, 1.0-math.Pow(u, 1.75)), 0.62)
		if beam < halfBeam*0.035 {
			beam = halfBeam * 0.035
		}
	}

	// Keel rises sharply forward into a classic spoon-bow ice-crushing ramp, and slightly at stern for propellers.
	keelY = 0
	if t > 0.70 {
		u := (t - 0.70) / 0.30
		keelY = hullTopY * 0.74 * math.Pow(u, 1.55)
	} else if t < 0.14 {
		u := (0.14 - t) / 0.14
		keelY = hullTopY * 0.32 * math.Pow(u, 1.6)
	}

	// Sheer line rises gently toward forecastle bow.
	deckY = hullTopY
	if t > 0.68 {
		u := (t - 0.68) / 0.32
		sheer := 0.22
		if style == "nuclear" {
			sheer = 0.28
		}
		deckY = hullTopY * (1.0 + sheer*u*u)
	} else if t < 0.16 {
		u := (0.16 - t) / 0.16
		deckY = hullTopY * (1.0 + 0.04*u*u)
	}
	return beam, keelY, deckY
}

func (b *micbkBuilder) buildHull(W, L, hullTopY float64, style string) {
	halfBeam := W * 0.5
	halfLen := L * 0.5
	const stations = 28

	// Cross-section vertical profile factors (from keel=0 to deck=1):
	// 0: keel bottom edge, 1: bilge turn, 2: ice-belt waterline, 3: mid freeboard, 4: sheer gunwale
	yFracs := [5]float64{0.0, 0.16, 0.48, 0.78, 1.0}
	xFracs := [5]float64{0.44, 0.88, 1.00, 0.99, 0.96}

	type stationRing struct {
		z      float64
		keelY  float64
		deckY  float64
		beam   float64
		port   [5]micbkVec3
		stbd   [5]micbkVec3
		keelPt micbkVec3
		deckPt micbkVec3
	}

	rings := make([]stationRing, stations+1)
	for i := 0; i <= stations; i++ {
		t := float64(i) / float64(stations)
		z := -halfLen + t*L
		beam, keelY, deckY := micbkHullProfile(t, halfBeam, hullTopY, style)
		// Narrower keel flat at bow & stern ends.
		keelFlat := 1.0
		if t > 0.74 {
			keelFlat = micbkClamp(1.0-(t-0.74)/0.24, 0.15, 1.0)
		} else if t < 0.16 {
			keelFlat = micbkClamp(t/0.16, 0.25, 1.0)
		}

		sr := stationRing{
			z:      z,
			keelY:  keelY,
			deckY:  deckY,
			beam:   beam,
			keelPt: micbkV(0, keelY, z),
			deckPt: micbkV(0, deckY, z),
		}
		for k := range 5 {
			y := micbkLerp(keelY, deckY, yFracs[k])
			xf := xFracs[k]
			if k == 0 {
				xf *= keelFlat
			}
			x := beam * xf
			sr.stbd[k] = micbkV(x, y, z)
			sr.port[k] = micbkV(-x, y, z)
		}
		rings[i] = sr
	}

	for i := 0; i < stations; i++ {
		r0 := rings[i]
		r1 := rings[i+1]

		// Keel flat bottom (outward normal -Y)
		b.addQuad(micbkMatHullLower, r0.port[0], r0.stbd[0], r1.stbd[0], r1.port[0], 1, 1)

		// Side hull plating (split at k=2 waterline ice-belt)
		for k := 0; k < 4; k++ {
			mat := micbkMatHullLower
			if k >= 2 {
				mat = micbkMatHullUpper
			}
			// Starboard (+X outward)
			b.addQuad(mat, r0.stbd[k], r0.stbd[k+1], r1.stbd[k+1], r1.stbd[k], 1, 1)
			// Port (-X outward)
			b.addQuad(mat, r0.port[k+1], r0.port[k], r1.port[k], r1.port[k+1], 1, 1)
		}

		// Main weather deck surface (+Y outward)
		b.addQuad(micbkMatDeck, r0.port[4], r1.port[4], r1.stbd[4], r0.stbd[4], 1, 1)

		// Raised gunwale / bulwark rail along port and starboard edges
		railH := hullTopY * 0.14
		if i > stations*7/10 {
			railH = hullTopY * 0.22 // higher forecastle bulwark against Arctic seas
		}
		railT := W * 0.022
		for _, side := range []float64{-1, 1} {
			p0 := r0.stbd[4]
			p1 := r1.stbd[4]
			if side < 0 {
				p0 = r0.port[4]
				p1 = r1.port[4]
			}
			inShift := -side * railT
			o0 := p0
			o1 := p1
			o2 := micbkV(p1.X, p1.Y+railH, p1.Z)
			o3 := micbkV(p0.X, p0.Y+railH, p0.Z)
			in0 := micbkV(p0.X+inShift, p0.Y, p0.Z)
			in1 := micbkV(p1.X+inShift, p1.Y, p1.Z)
			in2 := micbkV(p1.X+inShift, p1.Y+railH, p1.Z)
			in3 := micbkV(p0.X+inShift, p0.Y+railH, p0.Z)

			bulwarkMat := micbkMatHullUpper
			if style == "nuclear" && i > stations*6/10 {
				bulwarkMat = micbkMatAccent
			}
			if side > 0 {
				b.addQuad(bulwarkMat, o0, o3, o2, o1, 1, 1)
				b.addQuad(micbkMatSuperstructure, in0, in1, in2, in3, 1, 1)
				b.addQuad(micbkMatDarkSteel, o3, in3, in2, o2, 1, 1)
			} else {
				b.addQuad(bulwarkMat, o0, o1, o2, o3, 1, 1)
				b.addQuad(micbkMatSuperstructure, in0, in3, in2, in1, 1, 1)
				b.addQuad(micbkMatDarkSteel, o3, o2, in2, in3, 1, 1)
			}
		}

		// Heavy external ice-belt rubbing strake along the waterline
		if i >= 1 && i < stations-1 {
			strakeH := hullTopY * 0.08
			strakeOut := W * 0.018
			strakeMat := micbkMatDarkSteel
			if style == "nuclear" {
				strakeMat = micbkMatAccent
			}
			for _, side := range []float64{-1, 1} {
				a0 := r0.stbd[2]
				a1 := r1.stbd[2]
				if side < 0 {
					a0 = r0.port[2]
					a1 = r1.port[2]
				}
				dx := side * strakeOut
				q0 := micbkV(a0.X+dx, a0.Y-strakeH*0.5, a0.Z)
				q1 := micbkV(a1.X+dx, a1.Y-strakeH*0.5, a1.Z)
				q2 := micbkV(a1.X+dx, a1.Y+strakeH*0.5, a1.Z)
				q3 := micbkV(a0.X+dx, a0.Y+strakeH*0.5, a0.Z)
				if side > 0 {
					b.addQuad(strakeMat, q0, q3, q2, q1, 1, 1)
					b.addQuad(strakeMat, micbkV(a0.X, a0.Y+strakeH*0.5, a0.Z), micbkV(a1.X, a1.Y+strakeH*0.5, a1.Z), q2, q3, 1, 1)
				} else {
					b.addQuad(strakeMat, q0, q1, q2, q3, 1, 1)
					b.addQuad(strakeMat, micbkV(a0.X, a0.Y+strakeH*0.5, a0.Z), q3, q2, micbkV(a1.X, a1.Y+strakeH*0.5, a1.Z), 1, 1)
				}
			}
		}
	}

	// Cap stern transom (-Z outward)
	rs := rings[0]
	for k := 0; k < 4; k++ {
		mat := micbkMatHullLower
		if k >= 2 {
			mat = micbkMatHullUpper
		}
		b.addQuad(mat, rs.stbd[k], rs.port[k], rs.port[k+1], rs.stbd[k+1], 1, 1)
	}
	// Cap bow stem (+Z outward)
	rb := rings[stations]
	for k := 0; k < 4; k++ {
		mat := micbkMatHullLower
		if k >= 2 {
			mat = micbkMatHullUpper
		}
		b.addQuad(mat, rb.port[k], rb.stbd[k], rb.stbd[k+1], rb.port[k+1], 1, 1)
	}

	// Reinforced ice-knife prow rib on the bow stem
	prowW := W * 0.045
	if style == "nuclear" {
		prowW = W * 0.068
	}
	b.addCylinder(micbkMatDarkSteel,
		micbkV(0, rings[stations-4].keelY, rings[stations-4].z),
		micbkV(0, rb.deckY+hullTopY*0.18, rb.z+L*0.008),
		prowW*0.75, prowW*0.55, 8, true, true)

	// Coast-guard high-visibility diagonal racing stripe on port and starboard flanks
	if style == "cutter" {
		for _, side := range []float64{-1, 1} {
			for i := 14; i <= 21; i++ {
				r0 := rings[i]
				r1 := rings[i+1]
				p0 := r0.stbd[2]
				p1 := r1.stbd[2]
				t0 := r0.stbd[4]
				t1 := r1.stbd[4]
				if side < 0 {
					p0, p1 = r0.port[2], r1.port[2]
					t0, t1 = r0.port[4], r1.port[4]
				}
				if i >= 16 && i <= 19 {
					out := side * W * 0.012
					q0 := micbkV(p0.X+out, p0.Y, p0.Z)
					q1 := micbkV(p1.X+out, p1.Y, p1.Z)
					q2 := micbkV(t1.X+out, t1.Y, t1.Z+L*0.025)
					q3 := micbkV(t0.X+out, t0.Y, t0.Z+L*0.025)
					if side > 0 {
						b.addQuad(micbkMatAccent, q0, q3, q2, q1, 1, 1)
					} else {
						b.addQuad(micbkMatAccent, q0, q1, q2, q3, 1, 1)
					}
				}
			}
		}
	}

	// Bow bower anchors tucked into port & starboard hawse pockets
	anchorSt := stations - 4
	ar := rings[anchorSt]
	for _, side := range []float64{-1, 1} {
		ax := side * (ar.stbd[3].X + W*0.014)
		ay := micbkLerp(ar.stbd[2].Y, ar.stbd[4].Y, 0.52)
		az := ar.z
		b.addCylinder(micbkMatDarkSteel, micbkV(ax, ay-hullTopY*0.14, az), micbkV(ax, ay+hullTopY*0.14, az), W*0.015, W*0.015, 6, true, true)
		b.addBox(micbkMatDarkSteel, ax, ay-hullTopY*0.14, az, W*0.032, hullTopY*0.07, L*0.018)
		b.addBox(micbkMatDarkSteel, ax, ay-hullTopY*0.08, az-L*0.010, W*0.022, hullTopY*0.13, L*0.008)
		b.addBox(micbkMatDarkSteel, ax, ay-hullTopY*0.08, az+L*0.010, W*0.022, hullTopY*0.13, L*0.008)
	}

	// Stern ice-class propulsion: twin shrouded propellers and heavy central rudder
	propY := hullTopY * 0.24
	propZ := -halfLen + L*0.055
	propR := math.Min(hullTopY*0.19, W*0.11)
	if propY-propR < hullTopY*0.04 {
		propR = propY - hullTopY*0.04
	}
	for _, side := range []float64{-1, 1} {
		px := side * W * 0.20
		// Shaft bossing
		b.addCylinder(micbkMatDarkSteel, micbkV(px, propY, propZ+L*0.06), micbkV(px, propY, propZ-L*0.015), propR*0.24, propR*0.18, 10, true, true)
		// 4 propeller blades
		for bl := range 4 {
			ang := float64(bl)*math.Pi*0.5 + 0.35
			tip := micbkV(px+math.Cos(ang)*propR, propY+math.Sin(ang)*propR, propZ)
			b.addCylinder(micbkMatAccent, micbkV(px, propY, propZ), tip, propR*0.16, propR*0.08, 6, false, true)
		}
		// Protective Kort ice nozzle shroud (open-ended cylinder)
		b.addCylinder(micbkMatDarkSteel, micbkV(px, propY, propZ+L*0.014), micbkV(px, propY, propZ-L*0.014), propR*1.12, propR*1.08, 14, false, false)
	}
	// Heavy central rudder blade & stern ice-knife
	b.addBox(micbkMatDarkSteel, 0, hullTopY*0.25, -halfLen+L*0.022, W*0.036, hullTopY*0.36, L*0.032)
}

func (b *micbkBuilder) buildForedeck(W, L, H, hullTopY float64, style string) {
	halfLen := L * 0.5
	deckY := hullTopY

	// Forward anchor windlass & chain pipes
	windZ := halfLen * 0.72
	windY := deckY + H*0.028
	b.addBox(micbkMatDarkSteel, 0, deckY+H*0.012, windZ, W*0.32, H*0.024, L*0.042)
	b.addCylinder(micbkMatDarkSteel, micbkV(-W*0.16, windY, windZ), micbkV(W*0.16, windY, windZ), H*0.018, H*0.018, 10, true, true)
	for _, side := range []float64{-1, 1} {
		// Gypsy drums & chain pipes
		b.addCylinder(micbkMatAccent, micbkV(side*W*0.09, windY, windZ), micbkV(side*W*0.13, windY, windZ), H*0.024, H*0.024, 10, true, true)
		b.addCylinder(micbkMatDarkSteel, micbkV(side*W*0.10, deckY, windZ+L*0.025), micbkV(side*W*0.10, windY, windZ+L*0.005), W*0.016, W*0.016, 8, true, true)
		// Mooring bollards
		for _, bz := range []float64{halfLen * 0.58, halfLen * 0.80} {
			bx := side * W * 0.34
			if bz > halfLen*0.75 {
				bx = side * W * 0.22
			}
			b.addBox(micbkMatDarkSteel, bx, deckY+H*0.006, bz, W*0.045, H*0.012, L*0.018)
			b.addCylinder(micbkMatDarkSteel, micbkV(bx, deckY+H*0.012, bz-L*0.005), micbkV(bx, deckY+H*0.032, bz-L*0.005), W*0.010, W*0.010, 8, true, true)
			b.addCylinder(micbkMatDarkSteel, micbkV(bx, deckY+H*0.012, bz+L*0.005), micbkV(bx, deckY+H*0.032, bz+L*0.005), W*0.010, W*0.010, 8, true, true)
		}
	}

	// Forward cargo hatch coaming
	hatchZ := halfLen * 0.44
	b.addBox(micbkMatDarkSteel, 0, deckY+H*0.022, hatchZ, W*0.44, H*0.044, L*0.095)
	b.addBox(micbkMatHullUpper, 0, deckY+H*0.048, hatchZ, W*0.42, H*0.012, L*0.088)

	// Articulated forward deck crane (slew slightly varied by seed)
	craneX := -W * 0.24
	if style == "nuclear" {
		craneX = W * 0.24
	}
	craneZ := halfLen * 0.54
	craneYaw := b.rng.rangeFloat(-0.35, 0.35)
	pedTop := deckY + H*0.13
	b.addCylinder(micbkMatAccent, micbkV(craneX, deckY, craneZ), micbkV(craneX, pedTop, craneZ), W*0.048, W*0.038, 12, true, true)
	b.addBoxYaw(micbkMatAccent, craneX, pedTop+H*0.028, craneZ, W*0.095, H*0.056, L*0.034, craneYaw)
	b.addBoxYaw(micbkMatGlass, craneX+math.Sin(craneYaw)*L*0.016, pedTop+H*0.034, craneZ+math.Cos(craneYaw)*L*0.016, W*0.068, H*0.026, L*0.006, craneYaw)

	// Crane boom & jib
	boomLen := L * 0.14
	boomMid := micbkV(
		craneX+math.Sin(craneYaw)*boomLen*0.62,
		pedTop+H*0.14,
		craneZ+math.Cos(craneYaw)*boomLen*0.62,
	)
	boomTip := micbkV(
		craneX+math.Sin(craneYaw)*boomLen,
		pedTop+H*0.11,
		craneZ+math.Cos(craneYaw)*boomLen,
	)
	b.addCylinder(micbkMatAccent, micbkV(craneX, pedTop+H*0.03, craneZ), boomMid, W*0.024, W*0.018, 8, true, true)
	b.addCylinder(micbkMatAccent, boomMid, boomTip, W*0.018, W*0.012, 8, true, true)
	// Hydraulic piston & hanging hoist wire/hook
	b.addCylinder(micbkMatDarkSteel, micbkV(craneX, pedTop+H*0.005, craneZ+L*0.012), micbkLerpVec(micbkV(craneX, pedTop+H*0.03, craneZ), boomMid, 0.55), W*0.011, W*0.009, 6, true, true)
	b.addCylinder(micbkMatDarkSteel, boomTip, micbkV(boomTip.X, deckY+H*0.09, boomTip.Z), W*0.004, W*0.004, 6, true, true)
	b.addBox(micbkMatMarking, boomTip.X, deckY+H*0.082, boomTip.Z, W*0.028, H*0.022, W*0.028)

	// Style-specific foredeck features
	switch style {
	case "research":
		// Scientific ISO container laboratory modules on starboard & port forward deck
		for idx, cx := range []float64{W * 0.21, W * 0.02} {
			cz := halfLen*0.36 + float64(idx)*L*0.006
			mat := micbkMatSuperstructure
			if idx == 0 {
				mat = micbkMatAccent
			}
			cw, ch, cl := W*0.15, H*0.082, L*0.092
			b.addBox(mat, cx, deckY+ch*0.5, cz, cw, ch, cl)
			b.addBox(micbkMatDarkSteel, cx, deckY+ch+H*0.004, cz, cw*1.02, H*0.008, cl*1.02)
			// Corrugated container ribs
			for r := -2; r <= 2; r++ {
				rz := cz + float64(r)*cl*0.18
				b.addBox(micbkMatDarkSteel, cx+cw*0.51, deckY+ch*0.5, rz, W*0.005, ch*0.86, L*0.004)
			}
		}
	case "nuclear":
		// Reinforced Arctic V-breakwater wave deflector across foredeck
		bwZ := halfLen * 0.62
		bwH := H * 0.055
		b.addBoxYaw(micbkMatAccent, -W*0.18, deckY+bwH*0.5, bwZ, W*0.38, bwH, L*0.014, 0.28)
		b.addBoxYaw(micbkMatAccent, W*0.18, deckY+bwH*0.5, bwZ, W*0.38, bwH, L*0.014, -0.28)
		// Twin armored forward winch housings
		for _, side := range []float64{-1, 1} {
			b.addBox(micbkMatDarkSteel, side*W*0.26, deckY+H*0.032, halfLen*0.42, W*0.14, H*0.064, L*0.055)
		}
	case "cutter":
		// Armored bow deck turret / fire-fighting water cannon & searchlight tower
		turZ := halfLen * 0.62
		turY := deckY + H*0.055
		b.addCylinder(micbkMatSuperstructure, micbkV(0, deckY, turZ), micbkV(0, turY, turZ), W*0.095, W*0.085, 12, true, true)
		b.addDome(micbkMatSuperstructure, 0, turY, turZ, W*0.078, H*0.048, L*0.032, 12, 6, true)
		// Elevated turret cannon / high-pressure water monitor barrel
		turYaw := b.rng.rangeFloat(-0.22, 0.22)
		barrelEnd := micbkV(math.Sin(turYaw)*L*0.072, turY+H*0.052, turZ+math.Cos(turYaw)*L*0.072)
		b.addCylinder(micbkMatDarkSteel, micbkV(0, turY+H*0.022, turZ+L*0.010), barrelEnd, W*0.016, W*0.011, 8, true, true)
		b.addCylinder(micbkMatAccent, barrelEnd, micbkV(barrelEnd.X+math.Sin(turYaw)*L*0.010, barrelEnd.Y+H*0.004, barrelEnd.Z+math.Cos(turYaw)*L*0.010), W*0.015, W*0.012, 8, true, true)

		// Forward searchlight tower on starboard foredeck
		slX, slZ := W*0.24, halfLen*0.38
		slTop := deckY + H*0.15
		b.addCylinder(micbkMatSuperstructure, micbkV(slX, deckY, slZ), micbkV(slX, slTop, slZ), W*0.028, W*0.020, 10, true, true)
		b.addBox(micbkMatDarkSteel, slX, slTop+H*0.010, slZ, W*0.072, H*0.014, W*0.072)
		b.addCylinder(micbkMatDarkSteel, micbkV(slX, slTop+H*0.028, slZ-L*0.008), micbkV(slX, slTop+H*0.032, slZ+L*0.014), W*0.022, W*0.026, 10, true, false)
		b.addCylinder(micbkMatLightWarm, micbkV(slX, slTop+H*0.032, slZ+L*0.013), micbkV(slX, slTop+H*0.033, slZ+L*0.017), W*0.023, W*0.023, 10, false, true)
	}
}

func (b *micbkBuilder) buildSuperstructureAndBridge(W, L, H, hullTopY float64, style string, helipad bool) (bridgeTopY, mastZ float64) {
	// Tiered accommodation & bridge block positioned slightly forward of midship.
	superZ := L * 0.02
	if style == "cutter" {
		superZ = L * 0.04
	}
	deck1H := H * 0.115
	deck2H := H * 0.105
	deck3H := H * 0.095
	bridgeH := H * 0.090

	y1 := hullTopY + deck1H
	y2 := y1 + deck2H
	y3 := y2 + deck3H
	bridgeTopY = y3 + bridgeH

	// Tier 1: main accommodation + aft helicopter hangar / work house
	d1W := W * 0.80
	d1L := L * 0.42
	if style == "nuclear" {
		d1W = W * 0.86
		d1L = L * 0.48
	}
	b.addTaperedBox(micbkMatSuperstructure, 0, hullTopY, y1, superZ-L*0.02, d1W, d1L, d1W*0.97, d1L*0.96, -L*0.006)

	// Aft hangar door facing helipad/stern
	hangarZ := superZ - L*0.02 - d1L*0.495
	if helipad {
		b.addBox(micbkMatDarkSteel, 0, hullTopY+deck1H*0.48, hangarZ, d1W*0.46, deck1H*0.82, L*0.008)
		// Horizontal roll-up shutter ribs
		for r := 1; r <= 4; r++ {
			ry := hullTopY + deck1H*0.15*float64(r)
			b.addBox(micbkMatSuperstructure, 0, ry, hangarZ-L*0.005, d1W*0.44, H*0.005, L*0.004)
		}
	}

	// Tier 2: officers' & science/ops deck
	d2W := d1W * 0.86
	d2L := d1L * 0.72
	d2Z := superZ + L*0.025
	b.addTaperedBox(micbkMatSuperstructure, 0, y1, y2, d2Z, d2W, d2L, d2W*0.96, d2L*0.95, -L*0.005)
	// Accent stripe around Tier 2 coaming
	b.addBox(micbkMatAccent, 0, y1+H*0.010, d2Z, d2W*1.008, H*0.016, d2L*1.008)

	// Tier 3: upper chartroom / radio deck
	d3W := d2W * 0.84
	d3L := d2L * 0.68
	d3Z := d2Z + L*0.022
	b.addTaperedBox(micbkMatSuperstructure, 0, y2, y3, d3Z, d3W, d3L, d3W*0.96, d3L*0.94, -L*0.004)

	// Porthole / cabin window rows along port & starboard of Tier 1 and Tier 2
	for _, tier := range []struct {
		y, w, z, l float64
		count      int
	}{
		{hullTopY + deck1H*0.58, d1W * 0.99, superZ - L*0.01, d1L * 0.72, 6},
		{y1 + deck2H*0.56, d2W * 0.985, d2Z, d2L * 0.72, 5},
		{y2 + deck3H*0.56, d3W * 0.98, d3Z, d3L * 0.68, 4},
	} {
		for _, side := range []float64{-1, 1} {
			for k := 0; k < tier.count; k++ {
				frac := (float64(k)+0.5)/float64(tier.count) - 0.5
				wz := tier.z + frac*tier.l
				b.addBox(micbkMatGlass, side*tier.w*0.5, tier.y, wz, W*0.012, H*0.024, L*0.018)
			}
		}
	}

	// Tier 4: Panoramic Navigation Bridge & Full-Beam Cantilevered Bridge Wings
	bridgeZ := d3Z + L*0.025
	bridgeCoreW := d3W * 0.96
	bridgeCoreL := d3L * 0.66
	wingSpanW := W * 0.96
	wingL := bridgeCoreL * 0.42
	wingZ := bridgeZ + bridgeCoreL*0.18

	// Lower bridge bulkhead
	b.addTaperedBox(micbkMatSuperstructure, 0, y3, y3+bridgeH*0.44, bridgeZ, bridgeCoreW, bridgeCoreL, bridgeCoreW*1.03, bridgeCoreL*1.02, L*0.004)
	// Full-beam bridge wing deck & underside cantilevered struts
	b.addBox(micbkMatSuperstructure, 0, y3+bridgeH*0.22, wingZ, wingSpanW, bridgeH*0.44, wingL)
	for _, side := range []float64{-1, 1} {
		b.addCylinder(micbkMatSuperstructure,
			micbkV(side*d3W*0.44, y2+deck3H*0.55, wingZ),
			micbkV(side*wingSpanW*0.45, y3+bridgeH*0.02, wingZ),
			W*0.020, W*0.018, 8, true, true)
	}

	// Panoramic glazed bridge window band (warm-lit when -lit, dark glazing when unlit)
	winMat := micbkMatLightWarm
	winY0 := y3 + bridgeH*0.44
	winY1 := y3 + bridgeH*0.84
	b.addTaperedBox(winMat, 0, winY0, winY1, bridgeZ, bridgeCoreW*1.01, bridgeCoreL*0.99, bridgeCoreW*1.05, bridgeCoreL*1.03, L*0.005)
	b.addBox(winMat, 0, (winY0+winY1)*0.5, wingZ, wingSpanW*0.99, (winY1-winY0)*0.92, wingL*0.92)

	// Dark steel window mullions across bridge front and wings
	for m := -4; m <= 4; m++ {
		mx := float64(m) * wingSpanW * 0.105
		mz := wingZ + wingL*0.48
		if math.Abs(mx) < bridgeCoreW*0.48 {
			mz = bridgeZ + bridgeCoreL*0.52
		}
		b.addBox(micbkMatDarkSteel, mx, (winY0+winY1)*0.5, mz, W*0.009, winY1-winY0, L*0.008)
	}

	// Overhanging bridge sun-visor roof ("monkey island")
	b.addBox(micbkMatSuperstructure, 0, y3+bridgeH*0.92, bridgeZ+L*0.004, bridgeCoreW*1.08, bridgeH*0.16, bridgeCoreL*1.08)
	b.addBox(micbkMatSuperstructure, 0, y3+bridgeH*0.92, wingZ, wingSpanW*1.02, bridgeH*0.16, wingL*1.06)

	// Bridge wing searchlights & port/starboard navigation beacons
	for _, side := range []float64{-1, 1} {
		wx := side * wingSpanW * 0.46
		// Searchlight on bridge wing roof
		aimYaw := b.rng.rangeFloat(-0.25, 0.25) + side*0.15
		b.addCylinder(micbkMatDarkSteel, micbkV(wx, bridgeTopY, wingZ+wingL*0.12), micbkV(wx, bridgeTopY+H*0.030, wingZ+wingL*0.12), W*0.010, W*0.010, 8, true, true)
		pBack := micbkV(wx-math.Sin(aimYaw)*L*0.010, bridgeTopY+H*0.036, wingZ+wingL*0.12-math.Cos(aimYaw)*L*0.010)
		pFront := micbkV(wx+math.Sin(aimYaw)*L*0.014, bridgeTopY+H*0.034, wingZ+wingL*0.12+math.Cos(aimYaw)*L*0.014)
		b.addCylinder(micbkMatDarkSteel, pBack, pFront, W*0.018, W*0.022, 10, true, false)
		b.addCylinder(micbkMatLightWarm, pFront, micbkAdd(pFront, micbkMul(micbkNorm(micbkSub(pFront, pBack)), L*0.004)), W*0.019, W*0.019, 10, false, true)

		// Wingtip nav beacon
		b.addDome(micbkMatLightNav, side*wingSpanW*0.505, y3+bridgeH*0.72, wingZ+wingL*0.42, W*0.014, H*0.014, W*0.014, 8, 5, false)
	}

	// Enclosed orange polar free-fall / gravity lifeboats in steel davits on port & starboard
	lbZ := superZ - L*0.075
	lbY := y1 + H*0.042
	lbLen := L * 0.088
	lbW := W * 0.115
	lbH := H * 0.056
	for _, side := range []float64{-1, 1} {
		lx := side * (d1W*0.5 + lbW*0.52)
		// Twin steel A-frame davits
		for _, dz := range []float64{-lbLen * 0.34, lbLen * 0.34} {
			b.addCylinder(micbkMatDarkSteel, micbkV(side*d1W*0.48, y1, lbZ+dz), micbkV(lx+side*lbW*0.18, lbY+lbH*0.65, lbZ+dz), W*0.012, W*0.010, 6, true, true)
			b.addCylinder(micbkMatDarkSteel, micbkV(lx, lbY+lbH*0.35, lbZ+dz), micbkV(lx+side*lbW*0.18, lbY+lbH*0.65, lbZ+dz), W*0.006, W*0.006, 6, true, true)
		}
		// Streamlined enclosed lifeboat hull & canopy
		b.addDome(micbkMatAccent, lx, lbY, lbZ, lbW*0.5, lbH*0.52, lbLen*0.5, 12, 8, false)
		b.addBox(micbkMatGlass, lx+side*lbW*0.26, lbY+lbH*0.14, lbZ+lbLen*0.14, lbW*0.24, lbH*0.22, lbLen*0.22)
	}

	// Twin funnel stacks (+ twin nuclear reactor domes for nuclear style)
	funnelBaseY := y2
	funnelZ := superZ - L*0.11
	funnelTopY := bridgeTopY + H*0.12
	if style == "nuclear" {
		// Twin armored reactor containment domes aft of bridge
		domeY := y2
		for _, dz := range []float64{-L * 0.055, L * 0.025} {
			rDome := W * 0.165
			b.addCylinder(micbkMatDarkSteel, micbkV(0, domeY, funnelZ+dz), micbkV(0, domeY+H*0.032, funnelZ+dz), rDome*1.04, rDome*1.02, 16, true, true)
			b.addDome(micbkMatSuperstructure, 0, domeY+H*0.030, funnelZ+dz, rDome, H*0.095, rDome, 16, 8, true)
			b.addCylinder(micbkMatAccent, micbkV(0, domeY+H*0.024, funnelZ+dz), micbkV(0, domeY+H*0.036, funnelZ+dz), rDome*1.06, rDome*1.06, 16, false, false)
		}
		// Twin flanking Arctic heavy turbine stacks
		for _, side := range []float64{-1, 1} {
			fx := side * W * 0.23
			b.addTaperedBox(micbkMatDarkSteel, fx, funnelBaseY, funnelTopY, funnelZ-L*0.015, W*0.11, L*0.072, W*0.085, L*0.054, -L*0.016)
			b.addBox(micbkMatAccent, fx, funnelTopY-H*0.055, funnelZ-L*0.025, W*0.095, H*0.034, L*0.060)
			b.addCylinder(micbkMatDarkSteel, micbkV(fx, funnelTopY-H*0.01, funnelZ-L*0.031), micbkV(fx, funnelTopY+H*0.028, funnelZ-L*0.034), W*0.024, W*0.022, 10, true, true)
		}
	} else {
		funnelMat := micbkMatHullUpper
		if style == "cutter" {
			funnelMat = micbkMatAccent
		}
		for _, side := range []float64{-1, 1} {
			fx := side * W * 0.16
			b.addTaperedBox(funnelMat, fx, funnelBaseY, funnelTopY, funnelZ, W*0.115, L*0.068, W*0.088, L*0.050, -L*0.018)
			// Black soot cap
			b.addTaperedBox(micbkMatDarkSteel, fx, funnelTopY-H*0.032, funnelTopY+H*0.008, funnelZ-L*0.016, W*0.092, L*0.052, W*0.084, L*0.046, -L*0.004)
			// White identification band
			b.addBox(micbkMatSuperstructure, fx, funnelTopY-H*0.068, funnelZ-L*0.011, W*0.102, H*0.022, L*0.058)
			// Twin exhaust pipes
			for _, pz := range []float64{-L * 0.010, L * 0.010} {
				b.addCylinder(micbkMatDarkSteel, micbkV(fx, funnelTopY, funnelZ-L*0.018+pz), micbkV(fx, funnelTopY+H*0.026, funnelZ-L*0.020+pz), W*0.016, W*0.015, 8, true, true)
			}
		}
	}

	return bridgeTopY, bridgeZ - L*0.01
}

func (b *micbkBuilder) buildMastAndComms(W, L, H, bridgeTopY, mastZ float64, style string) {
	mastTopY := H * 0.96
	mastH := mastTopY - bridgeTopY
	if mastH < H*0.12 {
		mastH = H * 0.12
		mastTopY = bridgeTopY + mastH
	}

	// Tapered A-frame / steel mast legs
	legSpread := W * 0.13
	b.addCylinder(micbkMatSuperstructure, micbkV(-legSpread, bridgeTopY, mastZ), micbkV(-legSpread*0.25, mastTopY-mastH*0.18, mastZ-L*0.012), W*0.024, W*0.014, 10, true, true)
	b.addCylinder(micbkMatSuperstructure, micbkV(legSpread, bridgeTopY, mastZ), micbkV(legSpread*0.25, mastTopY-mastH*0.18, mastZ-L*0.012), W*0.024, W*0.014, 10, true, true)
	// Aft raked brace leg
	b.addCylinder(micbkMatSuperstructure, micbkV(0, bridgeTopY, mastZ-L*0.042), micbkV(0, mastTopY-mastH*0.24, mastZ-L*0.012), W*0.022, W*0.013, 10, true, true)
	// Central upper spire
	b.addCylinder(micbkMatDarkSteel, micbkV(0, mastTopY-mastH*0.28, mastZ-L*0.012), micbkV(0, mastTopY, mastZ-L*0.012), W*0.016, W*0.008, 10, true, true)

	// Ice-conning radar platform & yardarms
	platY := bridgeTopY + mastH*0.48
	yardY := bridgeTopY + mastH*0.72
	b.addBox(micbkMatDarkSteel, 0, platY, mastZ-L*0.006, W*0.30, H*0.012, L*0.036)
	b.addCylinder(micbkMatDarkSteel, micbkV(-W*0.28, yardY, mastZ-L*0.010), micbkV(W*0.28, yardY, mastZ-L*0.010), W*0.009, W*0.009, 8, true, true)

	// Dual spherical radar domes (radomes) on flanking sponsons
	radomeR := W * 0.068
	if style == "nuclear" {
		radomeR = W * 0.078
	}
	for _, side := range []float64{-1, 1} {
		rx := side * W * 0.14
		ry := platY + H*0.020
		rz := mastZ - L*0.006
		b.addCylinder(micbkMatDarkSteel, micbkV(rx, platY, rz), micbkV(rx, ry, rz), radomeR*0.68, radomeR*0.76, 12, true, true)
		b.addDome(micbkMatSuperstructure, rx, ry+radomeR*0.78, rz, radomeR, radomeR, radomeR, 14, 8, false)
	}

	// Rotating X-band and S-band radar scanner bars (yaw seeded deterministically)
	radarYaw1 := b.rng.rangeFloat(0, math.Pi)
	radarYaw2 := b.rng.rangeFloat(0, math.Pi)
	b.addBoxYaw(micbkMatSuperstructure, 0, platY+H*0.032, mastZ+L*0.012, W*0.22, H*0.012, L*0.008, radarYaw1)
	b.addBoxYaw(micbkMatSuperstructure, 0, yardY+H*0.022, mastZ-L*0.008, W*0.16, H*0.010, L*0.007, radarYaw2)

	// Whip communications antennas on yardarm tips
	for _, side := range []float64{-1, 1} {
		ax := side * W * 0.26
		whipH := mastH * b.rng.rangeFloat(0.24, 0.34)
		b.addCylinder(micbkMatDarkSteel, micbkV(ax, yardY, mastZ-L*0.010), micbkV(ax, yardY+whipH, mastZ-L*0.010), W*0.004, W*0.002, 6, true, true)
	}

	// Masthead steaming light (forward) & top red aircraft/ice-ops warning beacon
	b.addDome(micbkMatLightWarm, 0, yardY+H*0.012, mastZ+L*0.014, W*0.016, H*0.016, W*0.016, 8, 5, false)
	b.addDome(micbkMatLightNav, 0, mastTopY+H*0.014, mastZ-L*0.012, W*0.018, H*0.020, W*0.018, 10, 6, false)
}

func (b *micbkBuilder) buildAftDeck(W, L, H, hullTopY float64, helipad bool) {
	halfLen := L * 0.5
	if helipad {
		// Elevated aft helicopter flight deck with support trusses, H-marking, landing circle & perimeter safety netting
		padZ := -halfLen * 0.68
		padY := hullTopY + H*0.065
		padW := W * 0.86
		padL := L * 0.25
		padThick := H * 0.020

		// Support pillars & diagonal steel trusses down to stern weather deck
		for _, sx := range []float64{-0.36, 0, 0.36} {
			for _, sz := range []float64{-0.36, 0.36} {
				px := sx * padW
				pz := padZ + sz*padL
				b.addCylinder(micbkMatDarkSteel, micbkV(px, hullTopY, pz), micbkV(px, padY-padThick*0.5, pz), W*0.018, W*0.016, 8, true, true)
			}
		}
		// Flight deck slab
		b.addBox(micbkMatHelipad, 0, padY, padZ, padW, padThick, padL)
		// Steel deck coaming rim
		b.addBox(micbkMatDarkSteel, 0, padY-padThick*0.2, padZ, padW*1.015, padThick*0.65, padL*1.015)

		markY := padY + padThick*0.5 + 0.03
		ringR := math.Min(padW, padL) * 0.38
		// Yellow landing circle
		b.addRingDisk(micbkMatMarking, 0, markY, padZ, ringR*0.86, ringR, 24)
		// Centered "H" marking
		hSpan := ringR * 0.52
		hBarW := ringR * 0.14
		hThick := 0.02
		b.addBox(micbkMatMarking, -hSpan*0.5, markY+hThick*0.5, padZ, hBarW, hThick, hSpan*1.35)
		b.addBox(micbkMatMarking, hSpan*0.5, markY+hThick*0.5, padZ, hBarW, hThick, hSpan*1.35)
		b.addBox(micbkMatMarking, 0, markY+hThick*0.5, padZ, hSpan, hThick, hBarW)

		// Outward-angled perimeter safety netting frames & perimeter lights
		netOut := W * 0.045
		netDrop := H * 0.012
		edges := [][2]micbkVec3{
			{micbkV(-padW*0.5, padY, padZ-padL*0.5), micbkV(padW*0.5, padY, padZ-padL*0.5)},
			{micbkV(-padW*0.5, padY, padZ-padL*0.5), micbkV(-padW*0.5, padY, padZ+padL*0.5)},
			{micbkV(padW*0.5, padY, padZ-padL*0.5), micbkV(padW*0.5, padY, padZ+padL*0.5)},
		}
		edgeNormals := []micbkVec3{
			micbkV(0, 0, -1),
			micbkV(-1, 0, 0),
			micbkV(1, 0, 0),
		}
		for ei, e := range edges {
			en := edgeNormals[ei]
			p0Out := micbkAdd(e[0], micbkAdd(micbkMul(en, netOut), micbkV(0, -netDrop, 0)))
			p1Out := micbkAdd(e[1], micbkAdd(micbkMul(en, netOut), micbkV(0, -netDrop, 0)))
			// Outer safety rail
			b.addCylinder(micbkMatDarkSteel, p0Out, p1Out, W*0.006, W*0.006, 6, true, true)
			// Cross brackets
			for s := 0; s <= 4; s++ {
				u := float64(s) / 4.0
				a := micbkLerpVec(e[0], e[1], u)
				c := micbkLerpVec(p0Out, p1Out, u)
				b.addCylinder(micbkMatDarkSteel, a, c, W*0.005, W*0.005, 6, true, true)
			}
		}
		// Corner helipad perimeter lights
		for _, sx := range []float64{-0.46, 0.46} {
			for _, sz := range []float64{-0.46, 0.46} {
				b.addDome(micbkMatLightWarm, sx*padW, padY+padThick*0.5+H*0.008, padZ+sz*padL, W*0.012, H*0.010, W*0.012, 8, 4, true)
			}
		}
		return
	}

	// Open polar stern work deck (when -helipad=false): heavy towing winch, stern A-frame gantry & cargo reels
	winchZ := -halfLen * 0.56
	b.addBox(micbkMatDarkSteel, 0, hullTopY+H*0.032, winchZ, W*0.28, H*0.064, L*0.065)
	b.addCylinder(micbkMatAccent, micbkV(-W*0.10, hullTopY+H*0.042, winchZ), micbkV(W*0.10, hullTopY+H*0.042, winchZ), H*0.030, H*0.030, 12, true, true)

	// Stern oceanographic / towing A-frame gantry
	afZ := -halfLen * 0.84
	afTopY := hullTopY + H*0.22
	b.addCylinder(micbkMatAccent, micbkV(-W*0.30, hullTopY, afZ+L*0.02), micbkV(-W*0.22, afTopY, afZ-L*0.03), W*0.022, W*0.018, 8, true, true)
	b.addCylinder(micbkMatAccent, micbkV(W*0.30, hullTopY, afZ+L*0.02), micbkV(W*0.22, afTopY, afZ-L*0.03), W*0.022, W*0.018, 8, true, true)
	b.addCylinder(micbkMatAccent, micbkV(-W*0.24, afTopY, afZ-L*0.03), micbkV(W*0.24, afTopY, afZ-L*0.03), W*0.020, W*0.020, 8, true, true)

	// Deck cable reels / polar supply crates
	for _, side := range []float64{-1, 1} {
		b.addBox(micbkMatSuperstructure, side*W*0.26, hullTopY+H*0.030, -halfLen*0.66, W*0.13, H*0.060, L*0.065)
	}
}

func micbkLerpVec(a, b micbkVec3, t float64) micbkVec3 {
	return micbkV(micbkLerp(a.X, b.X, t), micbkLerp(a.Y, b.Y, t), micbkLerp(a.Z, b.Z, t))
}

func micbkBuild(opts micbkOptions) (*scenemodel.Built, micbkReport, error) {
	b := micbkNewBuilder(opts.Seed)
	matSpecs := micbkMaterials(opts.Style, opts.Lit)

	W := opts.Width
	L := opts.Depth
	H := opts.Height
	hullTopY := H * 0.28

	b.buildHull(W, L, hullTopY, opts.Style)
	b.buildForedeck(W, L, H, hullTopY, opts.Style)
	bridgeTopY, mastZ := b.buildSuperstructureAndBridge(W, L, H, hullTopY, opts.Style, opts.Helipad)
	b.buildMastAndComms(W, L, H, bridgeTopY, mastZ, opts.Style)
	b.buildAftDeck(W, L, H, hullTopY, opts.Helipad)

	// Ground strictly at y = 0 across all generated vertices.
	minY := math.Inf(1)
	for id := micbkMatID(0); id < micbkMatCount; id++ {
		for _, p := range b.sub[id].positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(minY)
		for id := micbkMatID(0); id < micbkMatCount; id++ {
			pos := b.sub[id].positions
			for i := range pos {
				pos[i].Y -= shift
			}
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var parts []scenemodel.Part
	var matNames []string
	totalVerts := 0
	totalTris := 0
	hasEmissive := false

	for id := micbkMatID(0); id < micbkMatCount; id++ {
		sm := &b.sub[id]
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		for _, p := range sm.positions {
			coords := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			for axis := range 3 {
				if coords[axis] < bMin[axis] {
					bMin[axis] = coords[axis]
				}
				if coords[axis] > bMax[axis] {
					bMax[axis] = coords[axis]
				}
			}
		}
		spec := matSpecs[id]
		if spec.emissive.X > 0 || spec.emissive.Y > 0 || spec.emissive.Z > 0 {
			hasEmissive = true
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sm.positions,
			Normals:   sm.normals,
			UVs:       sm.uvs,
			Indices:   authorwinding.WithArea(sm.positions, sm.indices),
		})
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:      spec.name,
				BaseColor: spec.color,
				Roughness: float32(spec.roughness),
				Metallic:  float32(spec.metallic),
				Emissive:  spec.emissive,
			},
		})
		matNames = append(matNames, spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = micbkCleanZero(bMin[axis])
		bMax[axis] = micbkCleanZero(bMax[axis])
	}

	nodeName := "icebreaker_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, micbkReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := micbkReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Helipad:     opts.Helipad,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func micbkWriteGLB(outPath string, opts micbkOptions) (micbkReport, error) {
	built, rep, err := micbkBuild(opts)
	if err != nil {
		return micbkReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return micbkReport{}, fmt.Errorf("gen mesh icebreaker: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return micbkReport{}, err
	}
	if err := micbkWriteFileAtomic(outPath, glbBytes); err != nil {
		return micbkReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func micbkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshicebreaker-*.tmp")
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

func micbkCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}
