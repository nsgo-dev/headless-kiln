package meshcas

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mcrgrDefaultPreset = "antique"
	mcrgrDefaultScale  = 1.0
	mcrgrDefaultSeed   = int64(1)
)

var MeshcashregisterCommand = &clikit.Command{
	Name:    "meshcashregister",
	Summary: "Generate procedural cash register and retail POS terminal GLBs (antique, retro, pos, cafe, open, scifi)",
	Define:  mcrgrDefine,
}

type mcrgrOptions struct {
	preset  string
	scale   float64
	open    bool
	lit     bool
	scanner bool
	finish  string
	seed    int64
}

type mcrgrReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Finish     string     `json:"finish"`
	Scale      float64    `json:"scale"`
	DrawerOpen bool       `json:"drawerOpen"`
	Lit        bool       `json:"lit"`
	Scanner    bool       `json:"scanner"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mcrgrResult struct {
	clikit.Result
	mcrgrReport
}

func mcrgrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		open    bool
		lit     bool
		scanner bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mcrgrDefaultPreset, "cash register `style`: antique, retro, pos, cafe, open, or scifi")
	fs.Float64Var(&scale, "scale", mcrgrDefaultScale, "uniform scale `factor` (> 0)")
	clikit.OpenSwitchVar(fs, &open, "open", false, "open `fraction`, 0 or 1: slide the cash drawer open to reveal compartments, banknotes, and coins")
	fs.BoolVar(&lit, "lit", true, "illuminate the display screen, price flags, or holographic emitter")
	fs.BoolVar(&scanner, "scanner", false, "include a countertop handheld barcode scanner and card terminal")
	fs.StringVar(&finish, "finish", "", "optional chassis surface `finish`: brass, beige, black, chrome, or scifi")
	fs.Int64Var(&seed, "seed", mcrgrDefaultSeed, "deterministic PRNG `seed` for bill stacks, coins, and receipt variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cashregister takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cashregister needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "antique", "retro", "pos", "cafe", "open", "scifi":
		default:
			return clikit.Usagef("-style must be antique, retro, pos, cafe, open, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "brass", "beige", "black", "chrome", "scifi":
			default:
				return clikit.Usagef("-finish must be brass, beige, black, chrome, or scifi, got %q", finish)
			}
		}

		opts := mcrgrOptions{
			preset:  preset,
			scale:   scale,
			open:    open,
			lit:     lit,
			scanner: scanner,
			finish:  finish,
			seed:    seed,
		}

		rep, err := mcrgrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrgrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcashregister"},
			mcrgrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, open=%t, lit=%t, scanner=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.DrawerOpen, rep.Lit, rep.Scanner, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mcrgrPalette holds PBR material properties for all register material slots.
type mcrgrPalette struct {
	finishName string

	bodyColor [3]float32
	bodyRough float32
	bodyMetal float32

	drawerColor [3]float32
	drawerRough float32
	drawerMetal float32

	keysColor [3]float32
	keysRough float32
	keysMetal float32

	screenOn    [3]float32
	screenOff   [3]float32
	screenGain  float32
	screenRough float32

	paperColor [3]float32
	paperRough float32

	billColor [3]float32
	billRough float32

	coinColor [3]float32
	coinRough float32
	coinMetal float32
}

func mcrgrDefaultFinish(preset string) string {
	switch preset {
	case "antique", "open":
		return "brass"
	case "retro":
		return "beige"
	case "pos":
		return "black"
	case "cafe":
		return "chrome"
	case "scifi":
		return "scifi"
	default:
		return "brass"
	}
}

func mcrgrBuildPalette(preset, finishOverride string) mcrgrPalette {
	var pal mcrgrPalette
	switch preset {
	case "retro":
		pal = mcrgrPalette{
			finishName:  "beige",
			bodyColor:   [3]float32{0.76, 0.72, 0.63},
			bodyRough:   0.52,
			bodyMetal:   0.04,
			drawerColor: [3]float32{0.26, 0.27, 0.29},
			drawerRough: 0.44,
			drawerMetal: 0.62,
			keysColor:   [3]float32{0.20, 0.21, 0.23},
			keysRough:   0.46,
			keysMetal:   0.05,
			screenOn:    [3]float32{0.18, 0.92, 0.46},
			screenOff:   [3]float32{0.05, 0.12, 0.08},
			screenGain:  2.2,
			screenRough: 0.14,
			paperColor:  [3]float32{0.93, 0.92, 0.88},
			paperRough:  0.86,
			billColor:   [3]float32{0.24, 0.48, 0.27},
			billRough:   0.82,
			coinColor:   [3]float32{0.84, 0.69, 0.26},
			coinRough:   0.26,
			coinMetal:   0.92,
		}
	case "pos":
		pal = mcrgrPalette{
			finishName:  "black",
			bodyColor:   [3]float32{0.11, 0.12, 0.14},
			bodyRough:   0.36,
			bodyMetal:   0.55,
			drawerColor: [3]float32{0.15, 0.16, 0.18},
			drawerRough: 0.40,
			drawerMetal: 0.68,
			keysColor:   [3]float32{0.32, 0.34, 0.38},
			keysRough:   0.34,
			keysMetal:   0.72,
			screenOn:    [3]float32{0.42, 0.72, 0.96},
			screenOff:   [3]float32{0.05, 0.06, 0.08},
			screenGain:  1.7,
			screenRough: 0.10,
			paperColor:  [3]float32{0.95, 0.95, 0.93},
			paperRough:  0.82,
			billColor:   [3]float32{0.22, 0.46, 0.25},
			billRough:   0.80,
			coinColor:   [3]float32{0.85, 0.70, 0.28},
			coinRough:   0.24,
			coinMetal:   0.92,
		}
	case "cafe":
		pal = mcrgrPalette{
			finishName:  "chrome",
			bodyColor:   [3]float32{0.90, 0.90, 0.89},
			bodyRough:   0.28,
			bodyMetal:   0.18,
			drawerColor: [3]float32{0.62, 0.46, 0.29},
			drawerRough: 0.56,
			drawerMetal: 0.02,
			keysColor:   [3]float32{0.78, 0.80, 0.82},
			keysRough:   0.24,
			keysMetal:   0.85,
			screenOn:    [3]float32{0.86, 0.90, 0.95},
			screenOff:   [3]float32{0.08, 0.09, 0.11},
			screenGain:  1.5,
			screenRough: 0.10,
			paperColor:  [3]float32{0.96, 0.95, 0.92},
			paperRough:  0.84,
			billColor:   [3]float32{0.23, 0.49, 0.28},
			billRough:   0.82,
			coinColor:   [3]float32{0.86, 0.72, 0.29},
			coinRough:   0.24,
			coinMetal:   0.92,
		}
	case "scifi":
		pal = mcrgrPalette{
			finishName:  "scifi",
			bodyColor:   [3]float32{0.16, 0.19, 0.24},
			bodyRough:   0.28,
			bodyMetal:   0.86,
			drawerColor: [3]float32{0.10, 0.12, 0.16},
			drawerRough: 0.34,
			drawerMetal: 0.82,
			keysColor:   [3]float32{0.34, 0.40, 0.48},
			keysRough:   0.26,
			keysMetal:   0.88,
			screenOn:    [3]float32{0.12, 0.88, 0.98},
			screenOff:   [3]float32{0.04, 0.11, 0.15},
			screenGain:  2.8,
			screenRough: 0.08,
			paperColor:  [3]float32{0.84, 0.92, 0.96},
			paperRough:  0.42,
			billColor:   [3]float32{0.18, 0.62, 0.48},
			billRough:   0.46,
			coinColor:   [3]float32{0.92, 0.76, 0.28},
			coinRough:   0.20,
			coinMetal:   0.96,
		}
	default:
		// antique and open share the ornate National brass & mahogany palette.
		pal = mcrgrPalette{
			finishName:  "brass",
			bodyColor:   [3]float32{0.76, 0.58, 0.24},
			bodyRough:   0.30,
			bodyMetal:   0.90,
			drawerColor: [3]float32{0.32, 0.15, 0.08},
			drawerRough: 0.44,
			drawerMetal: 0.04,
			keysColor:   [3]float32{0.91, 0.87, 0.76},
			keysRough:   0.32,
			keysMetal:   0.06,
			screenOn:    [3]float32{0.96, 0.84, 0.52},
			screenOff:   [3]float32{0.16, 0.15, 0.12},
			screenGain:  1.4,
			screenRough: 0.16,
			paperColor:  [3]float32{0.92, 0.88, 0.79},
			paperRough:  0.86,
			billColor:   [3]float32{0.23, 0.47, 0.25},
			billRough:   0.82,
			coinColor:   [3]float32{0.88, 0.72, 0.25},
			coinRough:   0.24,
			coinMetal:   0.94,
		}
	}

	if finishOverride != "" {
		pal.finishName = finishOverride
		switch finishOverride {
		case "brass":
			pal.bodyColor = [3]float32{0.78, 0.60, 0.25}
			pal.bodyRough = 0.28
			pal.bodyMetal = 0.92
		case "beige":
			pal.bodyColor = [3]float32{0.77, 0.73, 0.64}
			pal.bodyRough = 0.54
			pal.bodyMetal = 0.04
		case "black":
			pal.bodyColor = [3]float32{0.10, 0.11, 0.13}
			pal.bodyRough = 0.36
			pal.bodyMetal = 0.58
		case "chrome":
			pal.bodyColor = [3]float32{0.82, 0.85, 0.88}
			pal.bodyRough = 0.16
			pal.bodyMetal = 0.96
		case "scifi":
			pal.bodyColor = [3]float32{0.16, 0.20, 0.26}
			pal.bodyRough = 0.26
			pal.bodyMetal = 0.88
		}
	}

	if pal.finishName == "" {
		pal.finishName = mcrgrDefaultFinish(preset)
	}
	return pal
}

// mcrgrRNG is a deterministic splitmix64 PRNG.
type mcrgrRNG struct {
	state uint64
}

func mcrgrNewRNG(seed int64) *mcrgrRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mcrgrRNG{state: s}
}

func (r *mcrgrRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrgrRNG) nextFloat() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mcrgrRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextFloat()
}

type mcrgrVec3 struct {
	x, y, z float64
}

func mcrgrAdd(a, b mcrgrVec3) mcrgrVec3           { return mcrgrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mcrgrSub(a, b mcrgrVec3) mcrgrVec3           { return mcrgrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mcrgrScale(a mcrgrVec3, s float64) mcrgrVec3 { return mcrgrVec3{a.x * s, a.y * s, a.z * s} }

func mcrgrCross(a, b mcrgrVec3) mcrgrVec3 {
	return mcrgrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcrgrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcrgrUnit(a mcrgrVec3) mcrgrVec3 {
	nx, ny, nz := mcrgrNormalize3(a.x, a.y, a.z)
	return mcrgrVec3{nx, ny, nz}
}

func mcrgrTriNormal(a, b, c mcrgrVec3) (float64, float64, float64) {
	ux, uy, uz := b.x-a.x, b.y-a.y, b.z-a.z
	vx, vy, vz := c.x-a.x, c.y-a.y, c.z-a.z
	return mcrgrNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

type mcrgrXform struct {
	origin mcrgrVec3
	rx     mcrgrVec3
	ry     mcrgrVec3
	rz     mcrgrVec3
}

func mcrgrMakeXform(origin mcrgrVec3, rotX, rotY, rotZ float64) mcrgrXform {
	rot := func(v mcrgrVec3) mcrgrVec3 {
		cz, sz := math.Cos(rotZ), math.Sin(rotZ)
		v = mcrgrVec3{v.x*cz - v.y*sz, v.x*sz + v.y*cz, v.z}
		cx, sx := math.Cos(rotX), math.Sin(rotX)
		v = mcrgrVec3{v.x, v.y*cx - v.z*sx, v.y*sx + v.z*cx}
		cy, sy := math.Cos(rotY), math.Sin(rotY)
		v = mcrgrVec3{v.x*cy + v.z*sy, v.y, -v.x*sy + v.z*cy}
		return v
	}
	return mcrgrXform{
		origin: origin,
		rx:     rot(mcrgrVec3{1, 0, 0}),
		ry:     rot(mcrgrVec3{0, 1, 0}),
		rz:     rot(mcrgrVec3{0, 0, 1}),
	}
}

func (xf mcrgrXform) pt(p mcrgrVec3) mcrgrVec3 {
	return mcrgrVec3{
		x: xf.origin.x + xf.rx.x*p.x + xf.ry.x*p.y + xf.rz.x*p.z,
		y: xf.origin.y + xf.rx.y*p.x + xf.ry.y*p.y + xf.rz.y*p.z,
		z: xf.origin.z + xf.rx.z*p.x + xf.ry.z*p.y + xf.rz.z*p.z,
	}
}

type mcrgrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcrgrSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcrgrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcrgrSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcrgrSubmesh) addQuad(a, b, c, d mcrgrVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mcrgrTriNormal(a, b, c)
	ia := m.addVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func (m *mcrgrSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addBoxXform(mcrgrMakeXform(mcrgrVec3{cx, cy, cz}, 0, 0, 0), sx, sy, sz)
}

// addBoxXform appends an oriented box in xf local space with size (sx, sy, sz).
func (m *mcrgrSubmesh) addBoxXform(xf mcrgrXform, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	p := func(x, y, z float64) mcrgrVec3 { return xf.pt(mcrgrVec3{x, y, z}) }

	v000 := p(-hx, -hy, -hz)
	v100 := p(hx, -hy, -hz)
	v110 := p(hx, hy, -hz)
	v010 := p(-hx, hy, -hz)
	v001 := p(-hx, -hy, hz)
	v101 := p(hx, -hy, hz)
	v111 := p(hx, hy, hz)
	v011 := p(-hx, hy, hz)

	// +Z front
	m.addQuad(v001, v101, v111, v011, 0, 0, 1, 1)
	// -Z back
	m.addQuad(v100, v000, v010, v110, 0, 0, 1, 1)
	// +X right
	m.addQuad(v101, v100, v110, v111, 0, 0, 1, 1)
	// -X left
	m.addQuad(v000, v001, v011, v010, 0, 0, 1, 1)
	// +Y top
	m.addQuad(v011, v111, v110, v010, 0, 0, 1, 1)
	// -Y bottom
	m.addQuad(v000, v100, v101, v001, 0, 0, 1, 1)
}

// addWedge appends a trapezoidal prism along Y with bottom (bw, bd) at y0 and top (tw, td) at y1,
// optionally offset in Z by zTopShift.
func (m *mcrgrSubmesh) addWedge(cx, y0, y1, cz, bw, bd, tw, td, zTopShift float64) {
	bhx, bhz := bw*0.5, bd*0.5
	thx, thz := tw*0.5, td*0.5

	b0 := mcrgrVec3{cx - bhx, y0, cz + bhz}
	b1 := mcrgrVec3{cx + bhx, y0, cz + bhz}
	b2 := mcrgrVec3{cx + bhx, y0, cz - bhz}
	b3 := mcrgrVec3{cx - bhx, y0, cz - bhz}

	t0 := mcrgrVec3{cx - thx, y1, cz + zTopShift + thz}
	t1 := mcrgrVec3{cx + thx, y1, cz + zTopShift + thz}
	t2 := mcrgrVec3{cx + thx, y1, cz + zTopShift - thz}
	t3 := mcrgrVec3{cx - thx, y1, cz + zTopShift - thz}

	// Front (+Z), Right (+X), Back (-Z), Left (-X), Top (+Y), Bottom (-Y)
	m.addQuad(b0, b1, t1, t0, 0, 0, 1, 1)
	m.addQuad(b1, b2, t2, t1, 0, 0, 1, 1)
	m.addQuad(b2, b3, t3, t2, 0, 0, 1, 1)
	m.addQuad(b3, b0, t0, t3, 0, 0, 1, 1)
	m.addQuad(t0, t1, t2, t3, 0, 0, 1, 1)
	m.addQuad(b3, b2, b1, b0, 0, 0, 1, 1)
}

// addCylinderXform appends a closed cylinder/frustum along local +Y in xf from y0 to y1.
func (m *mcrgrSubmesh) addCylinderXform(xf mcrgrXform, y0, y1, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := xf.pt(mcrgrVec3{r0 * c0, y0, r0 * s0})
		p10 := xf.pt(mcrgrVec3{r0 * c1, y0, r0 * s1})
		p11 := xf.pt(mcrgrVec3{r1 * c1, y1, r1 * s1})
		p01 := xf.pt(mcrgrVec3{r1 * c0, y1, r1 * s0})

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// Outward winding: (p00, p01, p11, p10) has outward radial normal.
		m.addQuad(p00, p01, p11, p10, u0, 0, u1, 1)
	}

	// Top cap (+Y)
	if r1 > 1e-6 {
		tc := xf.pt(mcrgrVec3{0, y1, 0})
		tn := xf.ry
		ic := m.addVertex(tc.x, tc.y, tc.z, tn.x, tn.y, tn.z, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			pt := xf.pt(mcrgrVec3{r1 * ca, y1, r1 * sa})
			ring[i] = m.addVertex(pt.x, pt.y, pt.z, tn.x, tn.y, tn.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(ic, ring[next], ring[i])
		}
	}

	// Bottom cap (-Y)
	if r0 > 1e-6 {
		bc := xf.pt(mcrgrVec3{0, y0, 0})
		bn := mcrgrScale(xf.ry, -1)
		ic := m.addVertex(bc.x, bc.y, bc.z, bn.x, bn.y, bn.z, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			pt := xf.pt(mcrgrVec3{r0 * ca, y0, r0 * sa})
			ring[i] = m.addVertex(pt.x, pt.y, pt.z, bn.x, bn.y, bn.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(ic, ring[i], ring[next])
		}
	}
}

type mcrgrRig struct {
	body   *mcrgrSubmesh
	drawer *mcrgrSubmesh
	keys   *mcrgrSubmesh
	screen *mcrgrSubmesh
	paper  *mcrgrSubmesh
	bills  *mcrgrSubmesh
	coins  *mcrgrSubmesh
}

func mcrgrNewRig() *mcrgrRig {
	return &mcrgrRig{
		body:   &mcrgrSubmesh{},
		drawer: &mcrgrSubmesh{},
		keys:   &mcrgrSubmesh{},
		screen: &mcrgrSubmesh{},
		paper:  &mcrgrSubmesh{},
		bills:  &mcrgrSubmesh{},
		coins:  &mcrgrSubmesh{},
	}
}

// mcrgrAddDrawer builds the cash drawer plinth/housing and optional open tray with bills and coins.
func mcrgrAddDrawer(rig *mcrgrRig, rng *mcrgrRNG, width, height, depth float64, open bool, heistMessy bool, style string) {
	footH := 0.014
	footW := 0.032
	fx := width*0.5 - footW*0.75
	fz := depth*0.5 - footW*0.75
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			rig.keys.addBox(sx*fx, footH*0.5, sz*fz, footW, footH, footW)
		}
	}

	// Outer drawer housing shell
	shellY := footH + height*0.5
	rig.drawer.addBox(0, shellY, 0, width, height, depth)

	// Corner decorative brass/metal brackets on antique/open
	if style == "antique" {
		brW := 0.022
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				rig.body.addBox(sx*(width*0.5+0.002), shellY, sz*(depth*0.5+0.002), brW, height*0.92, brW)
			}
		}
		// Base plinth molding lip
		rig.drawer.addBox(0, footH+0.008, 0, width+0.018, 0.016, depth+0.018)
	}

	// Slide distance for the cash drawer tray
	slideZ := 0.008
	if open {
		slideZ = depth * 0.54
		if heistMessy {
			slideZ = depth * 0.64
		}
	}

	trayW := width - 0.028
	trayH := height - 0.018
	trayD := depth * 0.84
	trayBaseY := footH + 0.009
	frontZ := depth*0.5 + slideZ

	// Drawer front faceplate
	faceT := 0.016
	rig.drawer.addBox(0, trayBaseY+trayH*0.5, frontZ-faceT*0.5, trayW+0.012, trayH+0.004, faceT)

	// Drawer pull handle & keyhole escutcheon
	if style == "antique" {
		// Ornate brass handle bar + two posts + keyhole plate
		rig.body.addBox(0, trayBaseY+trayH*0.48, frontZ+0.015, 0.092, 0.012, 0.010)
		rig.body.addBox(-0.036, trayBaseY+trayH*0.48, frontZ+0.006, 0.012, 0.014, 0.014)
		rig.body.addBox(0.036, trayBaseY+trayH*0.48, frontZ+0.006, 0.012, 0.014, 0.014)
		rig.body.addBox(0, trayBaseY+trayH*0.72, frontZ+0.004, 0.024, 0.022, 0.005)
	} else {
		// Modern recessed lock cylinder & metallic handle bar
		rig.keys.addBox(0, trayBaseY+trayH*0.45, frontZ+0.007, 0.085, 0.010, 0.010)
		xfLock := mcrgrMakeXform(mcrgrVec3{trayW * 0.34, trayBaseY + trayH*0.58, frontZ}, math.Pi*0.5, 0, 0)
		rig.keys.addCylinderXform(xfLock, 0, 0.008, 0.009, 0.009, 10)
	}

	if !open {
		return
	}

	// Open drawer interior tray walls, floor, compartments, bills, and coins.
	trayCenterZ := frontZ - faceT - trayD*0.5
	wallT := 0.009
	floorT := 0.008

	// Tray bottom
	rig.drawer.addBox(0, trayBaseY+floorT*0.5, trayCenterZ, trayW, floorT, trayD)
	// Left & right side walls
	rig.drawer.addBox(-trayW*0.5+wallT*0.5, trayBaseY+trayH*0.5, trayCenterZ, wallT, trayH, trayD)
	rig.drawer.addBox(trayW*0.5-wallT*0.5, trayBaseY+trayH*0.5, trayCenterZ, wallT, trayH, trayD)
	// Rear tray wall
	rig.drawer.addBox(0, trayBaseY+trayH*0.5, trayCenterZ-trayD*0.5+wallT*0.5, trayW, trayH, wallT)

	// Mid cross-divider separating rear bill slots from front coin cups
	midZ := frontZ - faceT - trayD*0.34
	divH := trayH * 0.72
	rig.drawer.addBox(0, trayBaseY+floorT+divH*0.5, midZ, trayW-wallT*2, divH, 0.008)

	// 3 longitudinal dividers creating 4 bill slots and 4 coin slots
	innerW := trayW - wallT*2
	slotW := innerW / 4.0
	for i := 1; i <= 3; i++ {
		dx := -innerW*0.5 + float64(i)*slotW
		rig.drawer.addBox(dx, trayBaseY+floorT+divH*0.5, trayCenterZ, 0.007, divH, trayD-wallT*2)
	}

	// Populate the 4 rear bill compartments with stacked green banknotes
	billLen := trayD*0.50 - 0.02
	if billLen < 0.08 {
		billLen = 0.08
	}
	billW := slotW - 0.016
	billZoneZ := midZ - 0.010 - billLen*0.5
	for slot := 0; slot < 4; slot++ {
		cx := -innerW*0.5 + (float64(slot)+0.5)*slotW
		layers := 4 + int(rng.nextU64()%4)
		if heistMessy {
			layers += 2
		}
		yCur := trayBaseY + floorT + 0.002
		for l := 0; l < layers; l++ {
			bt := 0.0045
			jx := rng.rangeFloat(-0.004, 0.004)
			jz := rng.rangeFloat(-0.006, 0.006)
			rotY := rng.rangeFloat(-0.09, 0.09)
			rotX := 0.0
			if heistMessy && l == layers-1 {
				rotY = rng.rangeFloat(-0.28, 0.28)
				rotX = rng.rangeFloat(-0.08, 0.10)
				jz += 0.016
			}
			xfBill := mcrgrMakeXform(mcrgrVec3{cx + jx, yCur + bt*0.5, billZoneZ + jz}, rotX, rotY, 0)
			rig.bills.addBoxXform(xfBill, billW, bt, billLen)
			yCur += bt * 1.05
		}
		// Spring-loaded bill weight clip bar
		rig.keys.addBox(cx, yCur+0.004, billZoneZ-billLen*0.18, billW*0.42, 0.004, billLen*0.48)
	}

	// Populate the 4 front coin compartments with stacked brass/gold coins
	coinZoneZ := frontZ - faceT - trayD*0.17
	for slot := 0; slot < 4; slot++ {
		cx := -innerW*0.5 + (float64(slot)+0.5)*slotW
		stacks := 2 + int(rng.nextU64()%2)
		for s := 0; s < stacks; s++ {
			ox := rng.rangeFloat(-slotW*0.22, slotW*0.22)
			oz := rng.rangeFloat(-0.020, 0.020)
			coinR := 0.010 + 0.002*float64(slot%3)
			count := 4 + int(rng.nextU64()%6)
			coinH := float64(count) * 0.0024
			xfCoin := mcrgrMakeXform(mcrgrVec3{cx + ox, trayBaseY + floorT, coinZoneZ + oz}, 0, 0, 0)
			rig.coins.addCylinderXform(xfCoin, 0, coinH, coinR, coinR, 12)
		}
	}

	// Heist extra: fanned banknote & spilled coins resting on front lip and counter
	if heistMessy {
		xfLoose := mcrgrMakeXform(mcrgrVec3{-0.06, trayBaseY + trayH + 0.004, frontZ - 0.005}, 0.14, 0.32, -0.08)
		rig.bills.addBoxXform(xfLoose, billW*0.95, 0.003, billLen*0.95)
		for i := 0; i < 5; i++ {
			sx := rng.rangeFloat(-width*0.36, width*0.36)
			sz := frontZ + rng.rangeFloat(0.025, 0.085)
			xfSpill := mcrgrMakeXform(mcrgrVec3{sx, 0, sz}, 0, 0, 0)
			rig.coins.addCylinderXform(xfSpill, 0, 0.003, 0.011, 0.011, 12)
		}
	}
}

// mcrgrAddReceiptTape adds a curved paper receipt tape emerging from (x, y, z) and curling toward +Z.
func mcrgrAddReceiptTape(rig *mcrgrRig, rng *mcrgrRNG, x, y, z, tapeW, length float64) {
	segs := 7
	step := length / float64(segs)
	curl := rng.rangeFloat(0.14, 0.24)
	px, py, pz := x, y, z
	for i := 0; i < segs; i++ {
		t := float64(i) / float64(segs)
		pitch := -0.35 + t*1.15 + curl*t*t
		dy := math.Cos(pitch) * step
		dz := math.Sin(pitch) * step
		nx, ny, nz := px, py+dy, pz+dz
		mid := mcrgrVec3{(px + nx) * 0.5, (py + ny) * 0.5, (pz + nz) * 0.5}
		xf := mcrgrMakeXform(mid, pitch, 0, 0)
		rig.paper.addBoxXform(xf, tapeW, step*1.04, 0.0022)
		px, py, pz = nx, ny, nz
	}
}

// mcrgrAddScannerAccessory adds a handheld barcode scanner in a countertop cradle plus a contactless card-tap terminal.
func mcrgrAddScannerAccessory(rig *mcrgrRig, baseX, baseZ float64, scifi bool) {
	// Cradle base grounded at y=0
	cradleW, cradleH, cradleD := 0.092, 0.018, 0.115
	rig.drawer.addBox(baseX, cradleH*0.5, baseZ, cradleW, cradleH, cradleD)
	// Cradle neck & fork
	xfNeck := mcrgrMakeXform(mcrgrVec3{baseX, cradleH + 0.045, baseZ - 0.015}, -0.25, 0, 0)
	rig.drawer.addBoxXform(xfNeck, 0.028, 0.095, 0.022)

	// Handheld scanner grip
	xfGrip := mcrgrMakeXform(mcrgrVec3{baseX, cradleH + 0.072, baseZ + 0.008}, 0.38, 0, 0)
	rig.body.addCylinderXform(xfGrip, -0.055, 0.055, 0.014, 0.018, 12)
	// Trigger button
	xfTrig := mcrgrMakeXform(mcrgrVec3{baseX, cradleH + 0.095, baseZ + 0.032}, 0.38, 0, 0)
	rig.keys.addBoxXform(xfTrig, 0.014, 0.026, 0.012)

	// Flared scanner head
	xfHead := mcrgrMakeXform(mcrgrVec3{baseX, cradleH + 0.132, baseZ + 0.026}, -0.35, 0, 0)
	rig.body.addBoxXform(xfHead, 0.056, 0.040, 0.088)
	// Emitter scan window
	xfWin := mcrgrMakeXform(mcrgrVec3{baseX, cradleH + 0.120, baseZ + 0.068}, -0.35, 0, 0)
	rig.screen.addBoxXform(xfWin, 0.044, 0.022, 0.008)

	// Compact card-tap terminal in front of cradle
	cardX := baseX + 0.005
	cardZ := baseZ + 0.145
	rig.drawer.addBox(cardX, 0.010, cardZ, 0.086, 0.020, 0.112)
	xfCard := mcrgrMakeXform(mcrgrVec3{cardX, 0.044, cardZ}, -0.45, 0, 0)
	rig.body.addBoxXform(xfCard, 0.082, 0.024, 0.116)
	// Card terminal screen
	xfCardScr := mcrgrMakeXform(mcrgrVec3{cardX, 0.062, cardZ - 0.020}, -0.45, 0, 0)
	rig.screen.addBoxXform(xfCardScr, 0.064, 0.006, 0.044)
	// PIN keypad buttons (3x4)
	for r := 0; r < 4; r++ {
		for c := 0; c < 3; c++ {
			kx := (float64(c) - 1.0) * 0.018
			kz := 0.012 + float64(r)*0.013
			pt := xfCard.pt(mcrgrVec3{kx, 0.014, kz})
			xfKey := mcrgrMakeXform(pt, -0.45, 0, 0)
			rig.keys.addBoxXform(xfKey, 0.012, 0.006, 0.009)
		}
	}
	if scifi {
		// Glowing holo emitter ring on scanner dock
		rig.screen.addBox(baseX, cradleH+0.003, baseZ, cradleW+0.008, 0.004, cradleD+0.008)
	}
}

func mcrgrBuildAntique(rig *mcrgrRig, rng *mcrgrRNG, open bool, heistMessy bool) {
	baseW, baseH, baseD := 0.44, 0.105, 0.38
	mcrgrAddDrawer(rig, rng, baseW, baseH, baseD, open, heistMessy, "antique")

	yTop := 0.014 + baseH
	bodyW := 0.37
	bodyD := 0.31

	// Lower ornate brass chassis apron
	rig.body.addWedge(0, yTop, yTop+0.085, -0.01, bodyW+0.02, bodyD+0.02, bodyW, bodyD-0.02, -0.01)

	// Main sculpted brass body housing (stepped back toward the top)
	rig.body.addWedge(0, yTop+0.085, yTop+0.255, -0.045, bodyW, bodyD-0.06, bodyW-0.025, 0.165, -0.045)

	// Ornate side embossed molding ribs
	for _, sx := range []float64{-1, 1} {
		rig.body.addBox(sx*(bodyW*0.5+0.006), yTop+0.145, -0.045, 0.014, 0.15, 0.21)
		rig.body.addBox(sx*(bodyW*0.5+0.010), yTop+0.185, -0.055, 0.010, 0.016, 0.17)
		rig.body.addBox(sx*(bodyW*0.5+0.010), yTop+0.110, -0.035, 0.010, 0.016, 0.21)
	}

	// Sloped front keybank apron with 4 stepped rows x 6 columns of circular ivory mechanical keys
	keyCols := 6
	keyRows := 4
	for r := 0; r < keyRows; r++ {
		fr := float64(r)
		ky := yTop + 0.048 + fr*0.036
		kz := 0.132 - fr*0.030
		// Brass stepped terrace bar under each row
		rig.body.addBox(0, ky-0.016, kz-0.008, bodyW-0.035, 0.020, 0.032)
		for c := 0; c < keyCols; c++ {
			kx := (float64(c) - float64(keyCols-1)*0.5) * 0.048
			// Brass key stem
			xfStem := mcrgrMakeXform(mcrgrVec3{kx, ky - 0.010, kz}, 0.35, 0, 0)
			rig.body.addCylinderXform(xfStem, 0, 0.018, 0.0045, 0.0045, 8)
			// Circular ivory keycap
			xfCap := mcrgrMakeXform(mcrgrVec3{kx, ky + 0.005, kz + 0.006}, 0.35, 0, 0)
			rig.keys.addCylinderXform(xfCap, 0, 0.009, 0.0155, 0.0145, 14)
		}
	}

	// Upper glass price-flag marquee window box
	marqY := yTop + 0.285
	marqZ := -0.082
	marqW := bodyW - 0.038
	marqH := 0.072
	marqD := 0.088
	// Brass marquee frame (bottom, top, left, right)
	rig.body.addBox(0, marqY-marqH*0.5, marqZ, marqW+0.016, 0.014, marqD+0.012)
	rig.body.addBox(0, marqY+marqH*0.5, marqZ, marqW+0.020, 0.016, marqD+0.014)
	rig.body.addBox(-marqW*0.5, marqY, marqZ, 0.016, marqH, marqD)
	rig.body.addBox(marqW*0.5, marqY, marqZ, 0.016, marqH, marqD)
	// Ornate top brass crown crest & finials
	rig.body.addWedge(0, marqY+marqH*0.5+0.008, marqY+marqH*0.5+0.038, marqZ, marqW*0.72, 0.026, marqW*0.36, 0.018, 0)
	for _, sx := range []float64{-1, 1} {
		xfFin := mcrgrMakeXform(mcrgrVec3{sx * (marqW * 0.48), marqY + marqH*0.5 + 0.008, marqZ}, 0, 0, 0)
		rig.body.addCylinderXform(xfFin, 0, 0.028, 0.011, 0.004, 10)
	}
	// Glowing/glass price-flag marquee panes (front + back) & internal price-flag tabs
	rig.screen.addBox(0, marqY, marqZ, marqW-0.020, marqH-0.016, marqD-0.016)
	for i := 0; i < 4; i++ {
		fx := (float64(i) - 1.5) * 0.058
		rig.paper.addBox(fx, marqY-0.004, marqZ+0.026, 0.034, 0.036, 0.004)
	}

	// Iconic right-side manual crank handle
	crankX := bodyW*0.5 + 0.014
	crankY := yTop + 0.145
	crankZ := -0.025
	// Axle hub
	xfHub := mcrgrMakeXform(mcrgrVec3{crankX, crankY, crankZ}, 0, 0, -math.Pi*0.5)
	rig.body.addCylinderXform(xfHub, 0, 0.028, 0.022, 0.016, 12)
	// Crank arm
	xfArm := mcrgrMakeXform(mcrgrVec3{crankX + 0.028, crankY + 0.042, crankZ + 0.024}, 0.52, 0, 0)
	rig.body.addBoxXform(xfArm, 0.012, 0.105, 0.018)
	// Turned ivory/wood crank handle grip
	xfGrip := mcrgrMakeXform(mcrgrVec3{crankX + 0.034, crankY + 0.084, crankZ + 0.048}, 0, 0, -math.Pi*0.5)
	rig.keys.addCylinderXform(xfGrip, 0, 0.068, 0.013, 0.016, 12)

	// Left-side receipt paper roll hood & emerging receipt tape
	hoodX := -(bodyW*0.5 + 0.028)
	xfRoll := mcrgrMakeXform(mcrgrVec3{hoodX, yTop + 0.155, -0.035}, 0, 0, math.Pi*0.5)
	rig.body.addCylinderXform(xfRoll, -0.022, 0.028, 0.042, 0.042, 14)
	rig.paper.addCylinderXform(xfRoll, -0.016, 0.020, 0.034, 0.034, 14)
	tapeLen := 0.11
	if heistMessy {
		tapeLen = 0.22
	}
	mcrgrAddReceiptTape(rig, rng, hoodX-0.004, yTop+0.185, -0.010, 0.042, tapeLen)
}

func mcrgrBuildRetro(rig *mcrgrRig, rng *mcrgrRNG, open bool) {
	baseW, baseH, baseD := 0.44, 0.095, 0.41
	mcrgrAddDrawer(rig, rng, baseW, baseH, baseD, open, false, "modern")

	yTop := 0.014 + baseH
	// Chunky 1980s beige wedge polymer body
	rig.body.addWedge(0, yTop, yTop+0.135, -0.02, 0.41, 0.36, 0.38, 0.22, -0.06)

	// Rear raised printer & electronics hump
	rig.body.addBox(0, yTop+0.155, -0.105, 0.38, 0.055, 0.17)

	// Side cooling louver vents
	for _, sx := range []float64{-1, 1} {
		for i := 0; i < 4; i++ {
			rig.keys.addBox(sx*0.196, yTop+0.045+float64(i)*0.018, -0.08, 0.008, 0.007, 0.11)
		}
	}

	// Angled flat calculator keypad tray (5 rows x 6 cols)
	xfPad := mcrgrMakeXform(mcrgrVec3{0.035, yTop + 0.072, 0.055}, 0.48, 0, 0)
	rig.drawer.addBoxXform(xfPad, 0.285, 0.010, 0.185)
	for r := 0; r < 5; r++ {
		for c := 0; c < 6; c++ {
			kx := (float64(c) - 2.5) * 0.042
			kz := (float64(r) - 2.0) * 0.032
			kw := 0.032
			if r == 4 && c == 5 {
				// Oversized CASH / TOTAL bar
				kw = 0.038
			}
			pt := xfPad.pt(mcrgrVec3{kx, 0.011, kz})
			xfKey := mcrgrMakeXform(pt, 0.48, 0, 0)
			rig.keys.addBoxXform(xfKey, kw, 0.012, 0.024)
		}
	}

	// Operator recessed green VFD display panel
	xfOpDisp := mcrgrMakeXform(mcrgrVec3{0.045, yTop + 0.168, -0.022}, 0.25, 0, 0)
	rig.drawer.addBoxXform(xfOpDisp, 0.22, 0.042, 0.024)
	rig.screen.addBoxXform(mcrgrMakeXform(mcrgrVec3{0.045, yTop + 0.168, -0.010}, 0.25, 0, 0), 0.19, 0.028, 0.008)

	// Swiveling rear customer price pole with glowing green VFD head
	poleX := 0.135
	poleZ := -0.145
	xfPole := mcrgrMakeXform(mcrgrVec3{poleX, yTop + 0.175, poleZ}, 0, 0, 0)
	rig.keys.addCylinderXform(xfPole, 0, 0.185, 0.014, 0.012, 12)
	// Customer VFD head angled slightly
	xfCust := mcrgrMakeXform(mcrgrVec3{poleX, yTop + 0.375, poleZ}, 0, -0.18, 0)
	rig.body.addBoxXform(xfCust, 0.195, 0.068, 0.056)
	rig.drawer.addBoxXform(mcrgrMakeXform(mcrgrVec3{poleX, yTop + 0.375, poleZ - 0.024}, 0, -0.18, 0), 0.172, 0.048, 0.014)
	rig.screen.addBoxXform(mcrgrMakeXform(mcrgrVec3{poleX, yTop + 0.375, poleZ - 0.029}, 0, -0.18, 0), 0.158, 0.036, 0.006)

	// Left-side paper receipt roll bay & emerging tape
	xfRoll := mcrgrMakeXform(mcrgrVec3{-0.135, yTop + 0.175, -0.075}, 0, 0, math.Pi*0.5)
	rig.paper.addCylinderXform(xfRoll, -0.030, 0.030, 0.032, 0.032, 14)
	rig.drawer.addBox(-0.135, yTop+0.158, -0.075, 0.082, 0.036, 0.084)
	mcrgrAddReceiptTape(rig, rng, -0.135, yTop+0.195, -0.052, 0.056, 0.13)
}

func mcrgrBuildPOS(rig *mcrgrRig, rng *mcrgrRNG, open bool) {
	baseW, baseH, baseD := 0.42, 0.092, 0.40
	mcrgrAddDrawer(rig, rng, baseW, baseH, baseD, open, false, "modern")

	yTop := 0.014 + baseH

	// Heavy angled aluminum swivel pedestal stand
	rig.body.addBox(-0.02, yTop+0.012, -0.03, 0.16, 0.024, 0.16)
	xfStem := mcrgrMakeXform(mcrgrVec3{-0.02, yTop + 0.115, -0.045}, -0.26, 0, 0)
	rig.body.addBoxXform(xfStem, 0.072, 0.21, 0.038)
	// Swivel hinge barrel
	xfHinge := mcrgrMakeXform(mcrgrVec3{-0.02, yTop + 0.215, -0.068}, 0, 0, math.Pi*0.5)
	rig.keys.addCylinderXform(xfHinge, -0.055, 0.055, 0.018, 0.018, 12)

	// Sleek wide matte-black touchscreen POS monitor
	xfMon := mcrgrMakeXform(mcrgrVec3{-0.02, yTop + 0.255, -0.032}, -0.42, 0, 0)
	rig.body.addBoxXform(xfMon, 0.36, 0.23, 0.026)
	// Illuminated touchscreen glass face (+Z side of monitor)
	scrPt := xfMon.pt(mcrgrVec3{0, 0, 0.014})
	rig.screen.addBoxXform(mcrgrMakeXform(scrPt, -0.42, 0, 0), 0.332, 0.198, 0.005)

	// Rear compact customer display screen
	custPt := xfMon.pt(mcrgrVec3{0, 0.015, -0.022})
	rig.body.addBoxXform(mcrgrMakeXform(custPt, -0.15, 0, 0), 0.175, 0.105, 0.016)
	custScrPt := xfMon.pt(mcrgrVec3{0, 0.015, -0.031})
	rig.screen.addBoxXform(mcrgrMakeXform(custScrPt, -0.15, 0, 0), 0.156, 0.086, 0.004)

	// Side-mounted compact thermal receipt printer on left side of drawer
	prX := -0.29
	prZ := -0.04
	rig.body.addBox(prX, 0.068, prZ, 0.135, 0.136, 0.165)
	rig.keys.addBox(prX, 0.138, prZ+0.02, 0.082, 0.008, 0.014)
	mcrgrAddReceiptTape(rig, rng, prX, 0.142, prZ+0.02, 0.072, 0.12)
}

func mcrgrBuildCafe(rig *mcrgrRig, rng *mcrgrRNG, open bool) {
	// Natural oak compact cash drawer plinth
	baseW, baseH, baseD := 0.36, 0.082, 0.33
	mcrgrAddDrawer(rig, rng, baseW, baseH, baseD, open, false, "modern")

	yTop := 0.014 + baseH

	// Minimalist white aluminum tablet swivel stand
	xfBase := mcrgrMakeXform(mcrgrVec3{0, yTop, -0.01}, 0, 0, 0)
	rig.body.addCylinderXform(xfBase, 0, 0.016, 0.085, 0.078, 20)
	xfArm := mcrgrMakeXform(mcrgrVec3{0, yTop + 0.095, -0.03}, -0.32, 0, 0)
	rig.keys.addBoxXform(xfArm, 0.042, 0.175, 0.024)

	// Slim minimalist white tablet POS enclosure
	xfTab := mcrgrMakeXform(mcrgrVec3{0, yTop + 0.215, 0.002}, -0.52, 0, 0)
	rig.body.addBoxXform(xfTab, 0.275, 0.192, 0.016)
	scrPt := xfTab.pt(mcrgrVec3{0, 0, 0.009})
	rig.screen.addBoxXform(mcrgrMakeXform(scrPt, -0.52, 0, 0), 0.252, 0.168, 0.004)

	// Square white contactless tap pad next to register (left front)
	padX := -0.245
	padZ := 0.065
	rig.body.addWedge(padX, 0.0, 0.024, padZ, 0.088, 0.088, 0.080, 0.080, -0.004)
	rig.screen.addBox(padX, 0.025, padZ-0.018, 0.044, 0.003, 0.010)

	// Minimalist white mini thermal receipt printer (left rear)
	rig.body.addBox(-0.245, 0.056, -0.085, 0.112, 0.112, 0.120)
	mcrgrAddReceiptTape(rig, rng, -0.245, 0.114, -0.065, 0.058, 0.095)

	// Coffee-shop counter tip jar on right side with folded bills & coins inside
	jarX := 0.255
	jarZ := 0.035
	xfJar := mcrgrMakeXform(mcrgrVec3{jarX, 0, jarZ}, 0, 0, 0)
	// Oak jar base & rim
	rig.drawer.addCylinderXform(xfJar, 0, 0.012, 0.052, 0.052, 16)
	rig.keys.addCylinderXform(xfJar, 0.135, 0.150, 0.048, 0.050, 16)
	// Jar walls built from 8 vertical panes so the interior bills & coins are visible
	rig.paper.addCylinderXform(xfJar, 0.012, 0.136, 0.050, 0.048, 16)
	// Tip bills sticking slightly out of the jar rim
	for i := 0; i < 3; i++ {
		ang := float64(i)*1.9 + rng.rangeFloat(-0.2, 0.2)
		bx := jarX + math.Cos(ang)*0.014
		bz := jarZ + math.Sin(ang)*0.014
		xfTip := mcrgrMakeXform(mcrgrVec3{bx, 0.148, bz}, rng.rangeFloat(-0.22, 0.22), ang, rng.rangeFloat(-0.18, 0.18))
		rig.bills.addBoxXform(xfTip, 0.034, 0.052, 0.004)
	}
	// A few coins resting beside the tip jar
	for i := 0; i < 3; i++ {
		cx := jarX + 0.065 + rng.rangeFloat(-0.015, 0.015)
		cz := jarZ + rng.rangeFloat(-0.04, 0.04)
		xfC := mcrgrMakeXform(mcrgrVec3{cx, 0, cz}, 0, 0, 0)
		rig.coins.addCylinderXform(xfC, 0, 0.003, 0.011, 0.011, 12)
	}
}

func mcrgrBuildSciFi(rig *mcrgrRig, rng *mcrgrRNG, open bool) {
	// Armored dark-titanium credit drawer base
	baseW, baseH, baseD := 0.44, 0.084, 0.39
	mcrgrAddDrawer(rig, rng, baseW, baseH, baseD, open, false, "modern")

	yTop := 0.014 + baseH

	// Chamfered futuristic dark-titanium console deck
	rig.body.addWedge(0, yTop, yTop+0.072, -0.01, 0.43, 0.37, 0.37, 0.31, -0.02)

	// Glowing perimeter accent strips
	rig.screen.addBox(0, yTop+0.010, 0.182, 0.38, 0.007, 0.008)
	rig.screen.addBox(-0.205, yTop+0.032, -0.01, 0.008, 0.008, 0.30)
	rig.screen.addBox(0.205, yTop+0.032, -0.01, 0.008, 0.008, 0.30)

	// Flush capacitive touch console with geometric illuminated keys
	xfConsole := mcrgrMakeXform(mcrgrVec3{0, yTop + 0.075, 0.055}, 0.24, 0, 0)
	rig.drawer.addBoxXform(xfConsole, 0.32, 0.010, 0.145)
	for r := 0; r < 3; r++ {
		for c := 0; c < 6; c++ {
			kx := (float64(c) - 2.5) * 0.046
			kz := (float64(r) - 1.0) * 0.038
			pt := xfConsole.pt(mcrgrVec3{kx, 0.009, kz})
			xfK := mcrgrMakeXform(pt, 0.24, 0, 0)
			rig.keys.addBoxXform(xfK, 0.034, 0.007, 0.024)
		}
	}

	// Cantilevered twin holographic emitter pylons
	for _, sx := range []float64{-1, 1} {
		xfPylon := mcrgrMakeXform(mcrgrVec3{sx * 0.155, yTop + 0.155, -0.095}, -0.18, 0, sx*-0.12)
		rig.body.addBoxXform(xfPylon, 0.032, 0.19, 0.046)
		// Emitter lens strip facing inward
		xfLens := mcrgrMakeXform(mcrgrVec3{sx * 0.138, yTop + 0.175, -0.088}, -0.18, 0, sx*-0.12)
		rig.screen.addBoxXform(xfLens, 0.008, 0.14, 0.020)
	}
	// Top bridge arch
	rig.body.addBox(0, yTop+0.252, -0.112, 0.34, 0.022, 0.042)

	// Floating-look holographic retail credit display panel
	xfHolo := mcrgrMakeXform(mcrgrVec3{0, yTop + 0.175, -0.068}, -0.22, 0, 0)
	rig.screen.addBoxXform(xfHolo, 0.265, 0.148, 0.006)
	// Secondary angled holo price bar above arch
	xfHoloTop := mcrgrMakeXform(mcrgrVec3{0, yTop + 0.295, -0.112}, 0.10, 0, 0)
	rig.screen.addBoxXform(xfHoloTop, 0.22, 0.042, 0.006)

	// Credit-chip reader slot on left front deck
	rig.keys.addBox(-0.14, yTop+0.082, 0.135, 0.068, 0.016, 0.054)
	rig.screen.addBox(-0.14, yTop+0.091, 0.135, 0.052, 0.003, 0.008)

	// Digital voucher printer strip on left rear
	mcrgrAddReceiptTape(rig, rng, -0.14, yTop+0.085, -0.055, 0.048, 0.085)
}

func mcrgrBuildScene(opts mcrgrOptions) (*scenemodel.Built, mcrgrReport, error) {
	rng := mcrgrNewRNG(opts.seed)
	pal := mcrgrBuildPalette(opts.preset, opts.finish)
	rig := mcrgrNewRig()

	drawerOpen := opts.open || opts.preset == "open"
	hasScanner := opts.scanner || opts.preset == "pos" || opts.preset == "scifi"

	switch opts.preset {
	case "antique":
		mcrgrBuildAntique(rig, rng, drawerOpen, false)
	case "open":
		mcrgrBuildAntique(rig, rng, true, true)
	case "retro":
		mcrgrBuildRetro(rig, rng, drawerOpen)
	case "pos":
		mcrgrBuildPOS(rig, rng, drawerOpen)
	case "cafe":
		mcrgrBuildCafe(rig, rng, drawerOpen)
	case "scifi":
		mcrgrBuildSciFi(rig, rng, drawerOpen)
	default:
		return nil, mcrgrReport{}, fmt.Errorf("gen mesh cashregister: unknown style %q", opts.preset)
	}

	if hasScanner {
		scanX := 0.30
		scanZ := 0.02
		if opts.preset == "cafe" {
			scanX = 0.38
		}
		mcrgrAddScannerAccessory(rig, scanX, scanZ, opts.preset == "scifi")
	}

	allSubs := []*mcrgrSubmesh{rig.body, rig.drawer, rig.keys, rig.screen, rig.paper, rig.bills, rig.coins}

	// Ground cleanly on y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range allSubs {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	scale32 := float32(opts.scale)
	shiftY := float32(-minY)
	for _, sub := range allSubs {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: p.X * scale32,
				Y: (p.Y + shiftY) * scale32,
				Z: p.Z * scale32,
			}
		}
	}

	screenCol := pal.screenOff
	var screenEmissive math3d.Vec3
	if opts.lit {
		screenCol = pal.screenOn
		screenEmissive = math3d.Vec3{
			X: pal.screenOn[0] * pal.screenGain,
			Y: pal.screenOn[1] * pal.screenGain,
			Z: pal.screenOn[2] * pal.screenGain,
		}
	}

	type mcrgrSlot struct {
		sub *mcrgrSubmesh
		mat scenemodel.Material
	}
	slots := []mcrgrSlot{
		{
			sub: rig.body,
			mat: scenemodel.Material{
				BaseColor: math3d.Vec4{X: pal.bodyColor[0], Y: pal.bodyColor[1], Z: pal.bodyColor[2], W: 1},
				Roughness: pal.bodyRough,
				Metallic:  pal.bodyMetal,
			},
		},
		{
			sub: rig.drawer,
			mat: scenemodel.Material{
				BaseColor: math3d.Vec4{X: pal.drawerColor[0], Y: pal.drawerColor[1], Z: pal.drawerColor[2], W: 1},
				Roughness: pal.drawerRough,
				Metallic:  pal.drawerMetal,
			},
		},
		{
			sub: rig.keys,
			mat: scenemodel.Material{
				BaseColor: math3d.Vec4{X: pal.keysColor[0], Y: pal.keysColor[1], Z: pal.keysColor[2], W: 1},
				Roughness: pal.keysRough,
				Metallic:  pal.keysMetal,
			},
		},
		{
			sub: rig.screen,
			mat: scenemodel.Material{
				BaseColor: math3d.Vec4{X: screenCol[0], Y: screenCol[1], Z: screenCol[2], W: 1},
				Emissive:  screenEmissive,
				Roughness: pal.screenRough,
				Metallic:  0.08,
			},
		},
		{
			sub: rig.paper,
			mat: scenemodel.Material{
				BaseColor: math3d.Vec4{X: pal.paperColor[0], Y: pal.paperColor[1], Z: pal.paperColor[2], W: 1},
				Roughness: pal.paperRough,
				Metallic:  0.0,
			},
		},
		{
			sub: rig.bills,
			mat: scenemodel.Material{
				BaseColor: math3d.Vec4{X: pal.billColor[0], Y: pal.billColor[1], Z: pal.billColor[2], W: 1},
				Roughness: pal.billRough,
				Metallic:  0.0,
			},
		},
		{
			sub: rig.coins,
			mat: scenemodel.Material{
				BaseColor: math3d.Vec4{X: pal.coinColor[0], Y: pal.coinColor[1], Z: pal.coinColor[2], W: 1},
				Roughness: pal.coinRough,
				Metallic:  pal.coinMetal,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cash_register")
	if err := root.AddChild(node); err != nil {
		return nil, mcrgrReport{}, fmt.Errorf("gen mesh cashregister: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cash_register": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cash_register",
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

	rep := mcrgrReport{
		Preset:     opts.preset,
		Finish:     pal.finishName,
		Scale:      opts.scale,
		DrawerOpen: drawerOpen,
		Lit:        opts.lit,
		Scanner:    hasScanner,
		Seed:       opts.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mcrgrCleanVec3(bMin),
		BoundsMax:  mcrgrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcrgrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mcrgrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcashregister-*.tmp")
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

func mcrgrWriteGLB(outPath string, opts mcrgrOptions) (mcrgrReport, error) {
	built, rep, err := mcrgrBuildScene(opts)
	if err != nil {
		return mcrgrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcrgrReport{}, fmt.Errorf("gen mesh cashregister: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcrgrReport{}, fmt.Errorf("gen mesh cashregister: mkdir: %w", err)
	}
	if err := mcrgrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcrgrReport{}, fmt.Errorf("gen mesh cashregister: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
