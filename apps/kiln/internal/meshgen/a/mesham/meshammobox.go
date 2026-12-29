package mesham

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
	mamoDefaultPreset = "can"
	mamoDefaultScale  = 1.0
	mamoDefaultRounds = 12
	mamoDefaultSeed   = int64(1)
	mamoMaxRounds     = 24
	mamoEmissiveMul   = 2.4
)

var MeshammoboxCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshammobox",
	Summary: "Generate procedural military ammo can, artillery crate, belted LMG box, open resupply box, sci-fi energy pack, and stacked pallet GLBs, and a wooden ammo crate, a tactical case and a sci-fi ordnance crate with hinged lids",
	Define:  mamoDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"wood-crate", "wood"}, {"tactical-case", "tactical"}, {"scifi-crate", "scifi"}},
	Command: mammcCommand,
})

type mamoOptions struct {
	Preset string
	Scale  float64
	Open   bool
	Rounds int
	Finish string
	Seed   int64
}

type mamoReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Open      bool       `json:"open"`
	Rounds    int        `json:"rounds"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mamoResult struct {
	clikit.Result
	mamoReport
}

func mamoDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		openLid bool
		rounds  int
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mamoDefaultPreset, "ammo box `style`: can, crate, open, belted, scifi, or stack")
	fs.Float64Var(&scale, "scale", mamoDefaultScale, "uniform `scale` multiplier (> 0)")
	clikit.OpenSwitchVar(fs, &openLid, "open", false, "open `fraction`, 0 or 1: open lid or hatch to reveal internal ammo")
	fs.IntVar(&rounds, "rounds", mamoDefaultRounds, "number of visible brass cartridges or energy cells (0..24)")
	fs.StringVar(&finish, "finish", "", "surface `finish`: olive, tan, wood, black, or scifi (default: style finish)")
	fs.Int64Var(&seed, "seed", mamoDefaultSeed, "deterministic PRNG `seed` for prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ammobox takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ammobox needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "can", "crate", "open", "belted", "scifi", "stack":
		default:
			return clikit.Usagef("-style must be can, crate, open, belted, scifi, or stack, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if rounds < 0 || rounds > mamoMaxRounds {
			return clikit.Usagef("-rounds must be in [0, %d], got %d", mamoMaxRounds, rounds)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "olive", "tan", "wood", "black", "scifi":
			default:
				return clikit.Usagef("-finish must be olive, tan, wood, black, or scifi, got %q", finish)
			}
		}

		opts := mamoOptions{
			Preset: preset,
			Scale:  scale,
			Open:   openLid,
			Rounds: rounds,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mamoWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mamoResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshammobox"},
			mamoReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, open=%t, rounds=%d, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Open, rep.Rounds, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mamoDefaultFinishForPreset(preset string) string {
	switch preset {
	case "crate":
		return "wood"
	case "belted":
		return "black"
	case "scifi":
		return "scifi"
	default:
		return "olive"
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & 3D Transform Math
// -----------------------------------------------------------------------------

type mamoRNG struct {
	state uint64
}

func mamoNewRNG(seed int64) *mamoRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mamoRNG{state: s}
}

func (r *mamoRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mamoRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func (r *mamoRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mamoVec3 struct {
	x, y, z float64
}

func (v mamoVec3) add(o mamoVec3) mamoVec3 { return mamoVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mamoVec3) sub(o mamoVec3) mamoVec3 { return mamoVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mamoVec3) mul(s float64) mamoVec3  { return mamoVec3{v.x * s, v.y * s, v.z * s} }
func (v mamoVec3) dot(o mamoVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mamoVec3) cross(o mamoVec3) mamoVec3 {
	return mamoVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mamoVec3) len() float64 { return math.Sqrt(v.dot(v)) }
func (v mamoVec3) norm() mamoVec3 {
	l := v.len()
	if l < 1e-12 {
		return mamoVec3{0, 1, 0}
	}
	return v.mul(1.0 / l)
}

// mamoXF represents an affine rigid transform (rotation matrix + translation).
type mamoXF struct {
	r [9]float64 // row-major 3x3
	t mamoVec3
}

func mamoIdentity() mamoXF {
	return mamoXF{r: [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}}
}

func mamoTranslate(x, y, z float64) mamoXF {
	return mamoXF{r: [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}, t: mamoVec3{x, y, z}}
}

func mamoRotX(rad float64) mamoXF {
	c, s := math.Cos(rad), math.Sin(rad)
	return mamoXF{r: [9]float64{1, 0, 0, 0, c, -s, 0, s, c}}
}

func mamoRotY(rad float64) mamoXF {
	c, s := math.Cos(rad), math.Sin(rad)
	return mamoXF{r: [9]float64{c, 0, s, 0, 1, 0, -s, 0, c}}
}

func mamoRotZ(rad float64) mamoXF {
	c, s := math.Cos(rad), math.Sin(rad)
	return mamoXF{r: [9]float64{c, -s, 0, s, c, 0, 0, 0, 1}}
}

func (a mamoXF) mul(b mamoXF) mamoXF {
	var out mamoXF
	for row := 0; row < 3; row++ {
		for col := 0; col < 3; col++ {
			out.r[row*3+col] = a.r[row*3+0]*b.r[0*3+col] +
				a.r[row*3+1]*b.r[1*3+col] +
				a.r[row*3+2]*b.r[2*3+col]
		}
	}
	out.t = a.applyPoint(b.t)
	return out
}

func (a mamoXF) applyPoint(p mamoVec3) mamoVec3 {
	return mamoVec3{
		x: a.r[0]*p.x + a.r[1]*p.y + a.r[2]*p.z + a.t.x,
		y: a.r[3]*p.x + a.r[4]*p.y + a.r[5]*p.z + a.t.y,
		z: a.r[6]*p.x + a.r[7]*p.y + a.r[8]*p.z + a.t.z,
	}
}

func (a mamoXF) applyNormal(n mamoVec3) mamoVec3 {
	v := mamoVec3{
		x: a.r[0]*n.x + a.r[1]*n.y + a.r[2]*n.z,
		y: a.r[3]*n.x + a.r[4]*n.y + a.r[5]*n.z,
		z: a.r[6]*n.x + a.r[7]*n.y + a.r[8]*n.z,
	}
	return v.norm()
}

// mamoBasisFromUp builds a rigid transform at origin with local +Y aligned to up and local +Z near hintZ.
func mamoBasisFromUp(origin, up, hintZ mamoVec3) mamoXF {
	yAxis := up.norm()
	xAxis := yAxis.cross(hintZ)
	if xAxis.len() < 1e-6 {
		xAxis = yAxis.cross(mamoVec3{1, 0, 0})
		if xAxis.len() < 1e-6 {
			xAxis = yAxis.cross(mamoVec3{0, 0, 1})
		}
	}
	xAxis = xAxis.norm()
	zAxis := xAxis.cross(yAxis).norm()
	return mamoXF{
		r: [9]float64{
			xAxis.x, yAxis.x, zAxis.x,
			xAxis.y, yAxis.y, zAxis.y,
			xAxis.z, yAxis.z, zAxis.z,
		},
		t: origin,
	}
}

// -----------------------------------------------------------------------------
// Submesh & Primitive Builders
// -----------------------------------------------------------------------------

type mamoSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mamoMeshSet struct {
	body     *mamoSubmesh
	wood     *mamoSubmesh
	hardware *mamoSubmesh
	brass    *mamoSubmesh
	copper   *mamoSubmesh
	stencil  *mamoSubmesh
	emissive *mamoSubmesh
}

func mamoNewMeshSet() *mamoMeshSet {
	return &mamoMeshSet{
		body:     &mamoSubmesh{},
		wood:     &mamoSubmesh{},
		hardware: &mamoSubmesh{},
		brass:    &mamoSubmesh{},
		copper:   &mamoSubmesh{},
		stencil:  &mamoSubmesh{},
		emissive: &mamoSubmesh{},
	}
}

func (ms *mamoMeshSet) all() []*mamoSubmesh {
	return []*mamoSubmesh{ms.body, ms.wood, ms.hardware, ms.brass, ms.copper, ms.stencil, ms.emissive}
}

func (m *mamoSubmesh) addVertex(p, n mamoVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mamoSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mamoSubmesh) addQuad(p0, p1, p2, p3, n mamoVec3, u0, v0, u1, v1 float64) {
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

// mamoAddBox appends an axis-aligned box centered at (cx, cy, cz) with full extents (sx, sy, sz) transformed by xf.
func mamoAddBox(m *mamoSubmesh, cx, cy, cz, sx, sy, sz float64, xf mamoXF) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	type faceDef struct {
		pts [4]mamoVec3
		n   mamoVec3
		u   float64
		v   float64
	}
	faces := [6]faceDef{
		// +X
		{
			pts: [4]mamoVec3{
				{cx + hx, cy - hy, cz + hz},
				{cx + hx, cy - hy, cz - hz},
				{cx + hx, cy + hy, cz - hz},
				{cx + hx, cy + hy, cz + hz},
			},
			n: mamoVec3{1, 0, 0}, u: sz, v: sy,
		},
		// -X
		{
			pts: [4]mamoVec3{
				{cx - hx, cy - hy, cz - hz},
				{cx - hx, cy - hy, cz + hz},
				{cx - hx, cy + hy, cz + hz},
				{cx - hx, cy + hy, cz - hz},
			},
			n: mamoVec3{-1, 0, 0}, u: sz, v: sy,
		},
		// +Y
		{
			pts: [4]mamoVec3{
				{cx - hx, cy + hy, cz + hz},
				{cx + hx, cy + hy, cz + hz},
				{cx + hx, cy + hy, cz - hz},
				{cx - hx, cy + hy, cz - hz},
			},
			n: mamoVec3{0, 1, 0}, u: sx, v: sz,
		},
		// -Y
		{
			pts: [4]mamoVec3{
				{cx - hx, cy - hy, cz - hz},
				{cx + hx, cy - hy, cz - hz},
				{cx + hx, cy - hy, cz + hz},
				{cx - hx, cy - hy, cz + hz},
			},
			n: mamoVec3{0, -1, 0}, u: sx, v: sz,
		},
		// +Z
		{
			pts: [4]mamoVec3{
				{cx - hx, cy - hy, cz + hz},
				{cx + hx, cy - hy, cz + hz},
				{cx + hx, cy + hy, cz + hz},
				{cx - hx, cy + hy, cz + hz},
			},
			n: mamoVec3{0, 0, 1}, u: sx, v: sy,
		},
		// -Z
		{
			pts: [4]mamoVec3{
				{cx + hx, cy - hy, cz - hz},
				{cx - hx, cy - hy, cz - hz},
				{cx - hx, cy + hy, cz - hz},
				{cx + hx, cy + hy, cz - hz},
			},
			n: mamoVec3{0, 0, -1}, u: sx, v: sy,
		},
	}

	for _, f := range faces {
		wn := xf.applyNormal(f.n)
		m.addQuad(
			xf.applyPoint(f.pts[0]),
			xf.applyPoint(f.pts[1]),
			xf.applyPoint(f.pts[2]),
			xf.applyPoint(f.pts[3]),
			wn, 0, 0, f.u, f.v,
		)
	}
}

// mamoAddBeveledBox adds a horizontally chamfered octagonal prism box for stamped steel and sci-fi armor hulls.
func mamoAddBeveledBox(m *mamoSubmesh, cx, cy, cz, sx, sy, sz, bevel float64, xf mamoXF) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	b := math.Min(bevel, math.Min(hx, hz)*0.45)
	if b <= 1e-6 {
		mamoAddBox(m, cx, cy, cz, sx, sy, sz, xf)
		return
	}
	// 8-point CCW footprint in XZ plane (looking down -Y, so x right, z forward -> CCW in math is right-to-front-to-left-to-back? Check winding!).
	// Using standard +Y normal: p[i] -> p[i+1] must wind CCW when viewed from +Y.
	// In right-handed coords (+X right, +Y up, +Z toward viewer), CCW from +Y goes: (+X, +Z) -> (+X, -Z) -> (-X, -Z) -> (-X, +Z).
	ring := [8][2]float64{
		{cx + hx - b, cz + hz},
		{cx + hx, cz + hz - b},
		{cx + hx, cz - hz + b},
		{cx + hx - b, cz - hz},
		{cx - hx + b, cz - hz},
		{cx - hx, cz - hz + b},
		{cx - hx, cz + hz - b},
		{cx - hx + b, cz + hz},
	}

	y0, y1 := cy-hy, cy+hy
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		p0 := mamoVec3{ring[i][0], y0, ring[i][1]}
		p1 := mamoVec3{ring[j][0], y0, ring[j][1]}
		p2 := mamoVec3{ring[j][0], y1, ring[j][1]}
		p3 := mamoVec3{ring[i][0], y1, ring[i][1]}
		edge := p1.sub(p0)
		// Outward normal for CCW ring: edge x (0,1,0) -> (edge.z, 0, -edge.x)? Let's verify:
		// For edge from (+hx, +hz-b) to (+hx, -hz+b), edge = (0, 0, -L).
		// (0,1,0) x (0,0,-L) = (-L, 0, 0) inward; edge x (0,1,0) = (L, 0, 0) outward!
		// Wait: for p0->p1->p2, (p1-p0) x (p2-p0) = edge x (0, sy, 0) = (-edge.z*sy, 0, edge.x*sy)?
		// Compute explicitly: a=(0,0,-1), b=(0,1,0) -> a x b = (a.y*b.z - a.z*b.y, a.z*b.x - a.x*b.z, a.x*b.y - a.y*b.x) = (1, 0, 0)!
		// So p0->p1->p2->p3 has outward normal (p1-p0) x (p2-p0).
		n := edge.cross(mamoVec3{0, 1, 0}).norm()
		segLen := edge.len()
		m.addQuad(
			xf.applyPoint(p0),
			xf.applyPoint(p1),
			xf.applyPoint(p2),
			xf.applyPoint(p3),
			xf.applyNormal(n), 0, 0, segLen, sy,
		)
	}

	// Top cap (+Y)
	topN := xf.applyNormal(mamoVec3{0, 1, 0})
	topCenter := m.addVertex(xf.applyPoint(mamoVec3{cx, y1, cz}), topN, 0.5, 0.5)
	topVerts := make([]uint32, 8)
	for i := 0; i < 8; i++ {
		u := (ring[i][0] - (cx - hx)) / sx
		v := (ring[i][1] - (cz - hz)) / sz
		topVerts[i] = m.addVertex(xf.applyPoint(mamoVec3{ring[i][0], y1, ring[i][1]}), topN, u, v)
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		m.addTri(topCenter, topVerts[i], topVerts[j])
	}

	// Bottom cap (-Y)
	botN := xf.applyNormal(mamoVec3{0, -1, 0})
	botCenter := m.addVertex(xf.applyPoint(mamoVec3{cx, y0, cz}), botN, 0.5, 0.5)
	botVerts := make([]uint32, 8)
	for i := 0; i < 8; i++ {
		u := (ring[i][0] - (cx - hx)) / sx
		v := (ring[i][1] - (cz - hz)) / sz
		botVerts[i] = m.addVertex(xf.applyPoint(mamoVec3{ring[i][0], y0, ring[i][1]}), botN, u, v)
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		m.addTri(botCenter, botVerts[j], botVerts[i])
	}
}

// mamoAddHollowBox builds an open-top rectangular container with floor and 4 walls centered horizontally at (cx, cz), base at y0.
func mamoAddHollowBox(m *mamoSubmesh, cx, y0, cz, sx, sy, sz, wallT, floorT float64, xf mamoXF) {
	// Floor slab
	mamoAddBox(m, cx, y0+floorT*0.5, cz, sx, floorT, sz, xf)
	wallH := sy - floorT
	if wallH <= 1e-6 {
		return
	}
	wallCY := y0 + floorT + wallH*0.5
	innerZ := sz - 2*wallT
	// Front (+Z) and Back (-Z) walls span full X
	mamoAddBox(m, cx, wallCY, cz+(sz-wallT)*0.5, sx, wallH, wallT, xf)
	mamoAddBox(m, cx, wallCY, cz-(sz-wallT)*0.5, sx, wallH, wallT, xf)
	// Left (-X) and Right (+X) walls span innerZ
	if innerZ > 1e-6 {
		mamoAddBox(m, cx-(sx-wallT)*0.5, wallCY, cz, wallT, wallH, innerZ, xf)
		mamoAddBox(m, cx+(sx-wallT)*0.5, wallCY, cz, wallT, wallH, innerZ, xf)
	}
}

// mamoAddCylinder appends a vertical cylinder/frustum with base at y0, height h, along local +Y.
func mamoAddCylinder(m *mamoSubmesh, cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool, xf mamoXF) {
	if segs < 6 {
		segs = 6
	}
	y1 := y0 + h
	dr := rBot - rTop
	slopeLen := math.Hypot(h, dr)
	ny := dr / slopeLen
	nr := h / slopeLen

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Angle increasing from +X toward -Z gives CCW when viewed from +Y.
		p0 := mamoVec3{cx + rBot*c0, y0, cz - rBot*s0}
		p1 := mamoVec3{cx + rBot*c1, y0, cz - rBot*s1}
		p2 := mamoVec3{cx + rTop*c1, y1, cz - rTop*s1}
		p3 := mamoVec3{cx + rTop*c0, y1, cz - rTop*s0}

		n0 := xf.applyNormal(mamoVec3{nr * c0, ny, -nr * s0})
		n1 := xf.applyNormal(mamoVec3{nr * c1, ny, -nr * s1})
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i0 := m.addVertex(xf.applyPoint(p0), n0, u0, 0)
		i1 := m.addVertex(xf.applyPoint(p1), n1, u1, 0)
		i2 := m.addVertex(xf.applyPoint(p2), n1, u1, 1)
		i3 := m.addVertex(xf.applyPoint(p3), n0, u0, 1)
		m.addTri(i0, i1, i2)
		m.addTri(i0, i2, i3)
	}

	if capTop && rTop > 1e-6 {
		n := xf.applyNormal(mamoVec3{0, 1, 0})
		center := m.addVertex(xf.applyPoint(mamoVec3{cx, y1, cz}), n, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(xf.applyPoint(mamoVec3{cx + rTop*c, y1, cz - rTop*s}), n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}

	if capBot && rBot > 1e-6 {
		n := xf.applyNormal(mamoVec3{0, -1, 0})
		center := m.addVertex(xf.applyPoint(mamoVec3{cx, y0, cz}), n, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(xf.applyPoint(mamoVec3{cx + rBot*c, y0, cz - rBot*s}), n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}
}

// mamoAddTubeSegment adds a capped cylindrical rod from p0 to p1 in local coordinates of xf.
func mamoAddTubeSegment(m *mamoSubmesh, p0, p1 mamoVec3, r float64, segs int, xf mamoXF) {
	dir := p1.sub(p0)
	h := dir.len()
	if h < 1e-6 {
		return
	}
	local := mamoBasisFromUp(p0, dir, mamoVec3{0, 0, 1})
	mamoAddCylinder(m, 0, 0, 0, r, r, h, segs, true, true, xf.mul(local))
}

// mamoAddCartridge builds a detailed brass-cased rifle/heavy cartridge standing upright along local +Y (base at y=0).
// Typical 1.0 scale height is ~0.072m (7.62 / .50-cal stylized game-readable scale).
func mamoAddCartridge(brass, copper, hardware *mamoSubmesh, xf mamoXF, scale float64, withLink bool) {
	rRim := 0.0072 * scale
	rBody := 0.0068 * scale
	rNeck := 0.0046 * scale
	rTip := 0.0012 * scale

	hRim := 0.0032 * scale
	hGroove := 0.0022 * scale
	hBody := 0.036 * scale
	hShoulder := 0.008 * scale
	hNeck := 0.006 * scale
	hBulletBase := 0.011 * scale
	hBulletTip := 0.010 * scale

	y := 0.0
	// Rim & extractor groove
	mamoAddCylinder(brass, 0, y, 0, rRim, rRim, hRim, 10, true, true, xf)
	y += hRim
	mamoAddCylinder(brass, 0, y, 0, rBody*0.86, rBody, hGroove, 10, false, false, xf)
	y += hGroove
	// Main brass casing body
	mamoAddCylinder(brass, 0, y, 0, rBody, rBody*0.95, hBody, 10, false, false, xf)
	y += hBody
	// Bottle-neck shoulder & neck
	mamoAddCylinder(brass, 0, y, 0, rBody*0.95, rNeck, hShoulder, 10, false, false, xf)
	y += hShoulder
	mamoAddCylinder(brass, 0, y, 0, rNeck, rNeck, hNeck, 10, false, true, xf)
	y += hNeck

	// Copper-jacketed ogive bullet
	mamoAddCylinder(copper, 0, y, 0, rNeck*0.96, rNeck*0.72, hBulletBase, 10, false, false, xf)
	y += hBulletBase
	mamoAddCylinder(copper, 0, y, 0, rNeck*0.72, rTip, hBulletTip, 10, false, true, xf)

	// Optional dark-steel disintegrating M27 belt link collar
	if withLink && hardware != nil {
		linkY := hRim + hGroove + hBody*0.35
		mamoAddCylinder(hardware, 0, linkY, 0, rBody*1.16, rBody*1.16, hBody*0.38, 10, true, true, xf)
		mamoAddBox(hardware, rBody*1.25, linkY+hBody*0.19, 0, rBody*1.1, hBody*0.26, rBody*0.55, xf)
	}
}

// mamoAddRifleMag builds a curved 30-round rifle magazine with ribs, floorplate, and top brass round.
func mamoAddRifleMag(body, hardware, brass, copper *mamoSubmesh, xf mamoXF) {
	segs := 5
	segH := 0.032
	magW := 0.024
	magD := 0.062
	curXF := xf
	// Floorplate at base
	mamoAddBox(hardware, 0, 0.004, 0, magW*1.16, 0.008, magD*1.08, curXF)
	curXF = curXF.mul(mamoTranslate(0, 0.008, 0))
	for i := 0; i < segs; i++ {
		mamoAddBox(body, 0, segH*0.5, 0, magW, segH*1.04, magD, curXF)
		// Stamped side reinforcing ribs
		mamoAddBox(hardware, 0, segH*0.5, -magD*0.22, magW*1.08, segH*0.72, 0.008, curXF)
		mamoAddBox(hardware, 0, segH*0.5, magD*0.18, magW*1.08, segH*0.72, 0.008, curXF)
		curXF = curXF.mul(mamoTranslate(0, segH, 0)).mul(mamoRotX(0.085))
	}
	// Feed lips + visible top brass cartridge
	mamoAddBox(hardware, -magW*0.42, 0.006, 0, 0.004, 0.012, magD*0.86, curXF)
	mamoAddBox(hardware, magW*0.42, 0.006, 0, 0.004, 0.012, magD*0.86, curXF)
	cartXF := curXF.mul(mamoTranslate(0, 0.006, -magD*0.36)).mul(mamoRotX(math.Pi * 0.5))
	mamoAddCartridge(brass, copper, nil, cartXF, 0.78, false)
}

// -----------------------------------------------------------------------------
// Reusable Assembly Builders (Ammo Can, Wooden Crate, Bullet Belt)
// -----------------------------------------------------------------------------

// mamoBuildAmmoCan builds a stamped-steel .50-cal M2A1 military ammo can grounded at local y=0.
// Dimensions: length (X) ~0.30m, height (Y) ~0.19m, width (Z) ~0.155m.
func mamoBuildAmmoCan(ms *mamoMeshSet, xf mamoXF, openLid bool, rounds int, rng *mamoRNG, addLooseWhenClosed bool) {
	const (
		canL   = 0.30
		canH   = 0.175
		canW   = 0.155
		wallT  = 0.009
		floorT = 0.010
		lidH   = 0.024
	)

	// Bottom recessed foot rim
	mamoAddBeveledBox(ms.body, 0, 0.006, 0, canL-0.008, 0.012, canW-0.008, 0.008, xf)

	if openLid {
		// Hollow stamped steel body
		mamoAddHollowBox(ms.body, 0, 0.010, 0, canL, canH-0.010, canW, wallT, floorT, xf)
	} else {
		// Solid beveled stamped steel body
		mamoAddBeveledBox(ms.body, 0, 0.010+(canH-0.010)*0.5, 0, canL, canH-0.010, canW, 0.008, xf)
	}

	// Horizontal embossed stiffening ribs along front (+Z) and back (-Z) faces
	for _, yRib := range []float64{0.052, 0.125} {
		mamoAddBox(ms.body, 0, yRib, canW*0.5+0.0025, canL-0.036, 0.011, 0.005, xf)
		mamoAddBox(ms.body, 0, yRib, -canW*0.5-0.0025, canL-0.036, 0.011, 0.005, xf)
	}

	// Yellow military stencil band & caliber bars on +Z side and +X front end
	mamoAddBox(ms.stencil, 0, 0.090, canW*0.5+0.0015, canL*0.62, 0.022, 0.003, xf)
	mamoAddBox(ms.stencil, 0, 0.090, -canW*0.5-0.0015, canL*0.62, 0.022, 0.003, xf)
	mamoAddBox(ms.stencil, canL*0.5+0.0015, 0.105, 0, 0.003, 0.018, canW*0.52, xf)

	// Rubber gasket lip around top rim
	mamoAddBox(ms.hardware, 0, canH+0.002, canW*0.5-0.004, canL-0.004, 0.005, 0.007, xf)
	mamoAddBox(ms.hardware, 0, canH+0.002, -canW*0.5+0.004, canL-0.004, 0.005, 0.007, xf)
	mamoAddBox(ms.hardware, -canL*0.5+0.004, canH+0.002, 0, 0.007, 0.005, canW-0.012, xf)
	mamoAddBox(ms.hardware, canL*0.5-0.004, canH+0.002, 0, 0.007, 0.005, canW-0.012, xf)

	// Rear hinge knuckles on -X end
	hingeX := -canL*0.5 - 0.006
	hingeY := canH
	mamoAddCylinder(ms.hardware, hingeX, hingeY, -0.042, 0.0065, 0.0065, 0.084, 10, true, true, xf.mul(mamoTranslate(hingeX, hingeY, 0)).mul(mamoRotX(math.Pi*0.5)).mul(mamoTranslate(-hingeX, -hingeY, 0)))
	mamoAddBox(ms.hardware, -canL*0.5-0.004, canH-0.016, -0.026, 0.010, 0.030, 0.016, xf)
	mamoAddBox(ms.hardware, -canL*0.5-0.004, canH-0.016, 0.026, 0.010, 0.030, 0.016, xf)

	// Front clamp latch on +X end
	mamoAddBox(ms.hardware, canL*0.5+0.006, canH-0.044, 0, 0.012, 0.068, 0.042, xf)
	mamoAddBox(ms.hardware, canL*0.5+0.014, canH-0.064, 0, 0.010, 0.026, 0.034, xf)
	if !openLid {
		// Engaged clamp bail wire pulling down on lid hook
		mamoAddTubeSegment(ms.hardware, mamoVec3{canL*0.5 + 0.012, canH - 0.020, -0.018}, mamoVec3{canL*0.5 + 0.012, canH + 0.012, -0.018}, 0.003, 8, xf)
		mamoAddTubeSegment(ms.hardware, mamoVec3{canL*0.5 + 0.012, canH - 0.020, 0.018}, mamoVec3{canL*0.5 + 0.012, canH + 0.012, 0.018}, 0.003, 8, xf)
		mamoAddTubeSegment(ms.hardware, mamoVec3{canL*0.5 + 0.012, canH + 0.012, -0.018}, mamoVec3{canL*0.5 + 0.012, canH + 0.012, 0.018}, 0.003, 8, xf)
	} else {
		// Unlatched bail hanging down
		mamoAddTubeSegment(ms.hardware, mamoVec3{canL*0.5 + 0.014, canH - 0.068, -0.016}, mamoVec3{canL*0.5 + 0.024, canH - 0.105, -0.016}, 0.003, 8, xf)
		mamoAddTubeSegment(ms.hardware, mamoVec3{canL*0.5 + 0.014, canH - 0.068, 0.016}, mamoVec3{canL*0.5 + 0.024, canH - 0.105, 0.016}, 0.003, 8, xf)
		mamoAddTubeSegment(ms.hardware, mamoVec3{canL*0.5 + 0.024, canH - 0.105, -0.016}, mamoVec3{canL*0.5 + 0.024, canH - 0.105, 0.016}, 0.003, 8, xf)
	}

	// Front small D-ring carry handle below latch
	mamoAddTubeSegment(ms.hardware, mamoVec3{canL*0.5 + 0.006, 0.056, -0.026}, mamoVec3{canL*0.5 + 0.016, 0.036, -0.026}, 0.0035, 8, xf)
	mamoAddTubeSegment(ms.hardware, mamoVec3{canL*0.5 + 0.006, 0.056, 0.026}, mamoVec3{canL*0.5 + 0.016, 0.036, 0.026}, 0.0035, 8, xf)
	mamoAddTubeSegment(ms.hardware, mamoVec3{canL*0.5 + 0.016, 0.036, -0.026}, mamoVec3{canL*0.5 + 0.016, 0.036, 0.026}, 0.004, 8, xf)

	// Hinged overhanging lid assembly
	lidXF := xf
	if openLid {
		// Pivot backward around rear hinge (-canL/2, canH)
		lidXF = xf.mul(mamoTranslate(hingeX, hingeY, 0)).mul(mamoRotZ(1.82)).mul(mamoTranslate(-hingeX, -hingeY, 0))
	}
	lidL := canL + 0.014
	lidW := canW + 0.014
	mamoAddBeveledBox(ms.body, 0, canH+lidH*0.5-0.002, 0, lidL, lidH, lidW, 0.008, lidXF)
	// Raised top stamping panel
	mamoAddBox(ms.body, 0, canH+lidH, 0, lidL-0.044, 0.005, lidW-0.044, lidXF)
	// Front latch catch lip on lid
	mamoAddBox(ms.hardware, lidL*0.5+0.004, canH+0.009, 0, 0.010, 0.014, 0.036, lidXF)

	// Fold-flat wire carry handle on top of lid
	mamoAddBox(ms.hardware, -0.062, canH+lidH+0.005, 0, 0.016, 0.008, 0.048, lidXF)
	mamoAddBox(ms.hardware, 0.062, canH+lidH+0.005, 0, 0.016, 0.008, 0.048, lidXF)
	handleY := canH + lidH + 0.010
	mamoAddTubeSegment(ms.hardware, mamoVec3{-0.062, handleY, -0.018}, mamoVec3{-0.062, handleY, 0.038}, 0.004, 8, lidXF)
	mamoAddTubeSegment(ms.hardware, mamoVec3{0.062, handleY, -0.018}, mamoVec3{0.062, handleY, 0.038}, 0.004, 8, lidXF)
	mamoAddTubeSegment(ms.hardware, mamoVec3{-0.062, handleY, 0.038}, mamoVec3{0.062, handleY, 0.038}, 0.0048, 8, lidXF)

	// Internal or loose brass cartridges
	if rounds > 0 {
		if openLid {
			// Tray platform inside cavity so cartridges stand prominently visible near rim
			trayY := canH - 0.068
			mamoAddBox(ms.hardware, 0, trayY-0.004, 0, canL-2*wallT-0.008, 0.008, canW-2*wallT-0.008, xf)
			cols := 8
			rows := 3
			placed := 0
			for r := 0; r < rows && placed < rounds; r++ {
				for c := 0; c < cols && placed < rounds; c++ {
					rx := -0.105 + float64(c)*0.030 + rng.rangeF(-0.0015, 0.0015)
					rz := -0.042 + float64(r)*0.042 + rng.rangeF(-0.0015, 0.0015)
					cXF := xf.mul(mamoTranslate(rx, trayY, rz)).mul(mamoRotY(rng.rangeF(0, 2*math.Pi)))
					mamoAddCartridge(ms.brass, ms.copper, nil, cXF, 1.05, false)
					placed++
				}
			}
		} else if addLooseWhenClosed {
			// Place a small neat cluster of loose brass cartridges beside the front-right of the closed can
			nLoose := rounds
			if nLoose > 8 {
				nLoose = 8
			}
			for i := 0; i < nLoose; i++ {
				if i < nLoose-1 || nLoose == 1 {
					// Standing cartridge beside +Z side
					rx := -0.08 + float64(i)*0.026 + rng.rangeF(-0.002, 0.002)
					rz := canW*0.5 + 0.034 + rng.rangeF(-0.006, 0.006)
					cXF := xf.mul(mamoTranslate(rx, 0, rz)).mul(mamoRotY(rng.rangeF(0, 2*math.Pi)))
					mamoAddCartridge(ms.brass, ms.copper, nil, cXF, 1.0, false)
				} else {
					// One cartridge lying on its side at y = radius
					rx := 0.095 + rng.rangeF(-0.004, 0.004)
					rz := canW*0.5 + 0.042
					cXF := xf.mul(mamoTranslate(rx, 0.0072, rz)).mul(mamoRotY(0.45 + rng.rangeF(-0.2, 0.2))).mul(mamoRotZ(math.Pi * 0.5))
					mamoAddCartridge(ms.brass, ms.copper, nil, cXF, 1.0, false)
				}
			}
		}
	}
}

// mamoBuildWoodCrate builds a slatted wooden military artillery crate grounded at local y=0.
// Dimensions: length (X) ~0.64m, width (Z) ~0.36m, height (Y) ~0.28m.
func mamoBuildWoodCrate(ms *mamoMeshSet, xf mamoXF, openLid bool, rounds int, rng *mamoRNG, addLooseWhenClosed bool) {
	const (
		crateL = 0.64
		crateW = 0.36
		skidH  = 0.030
		bodyH  = 0.215
		lidH   = 0.036
		wallT  = 0.022
	)

	// Two bottom wooden runner skids resting on y=0
	mamoAddBox(ms.wood, 0, skidH*0.5, -crateW*0.36, crateL-0.02, skidH, 0.055, xf)
	mamoAddBox(ms.wood, 0, skidH*0.5, crateW*0.36, crateL-0.02, skidH, 0.055, xf)

	baseY := skidH
	if openLid {
		mamoAddHollowBox(ms.wood, 0, baseY, 0, crateL-0.012, bodyH, crateW-0.012, wallT, 0.020, xf)
	} else {
		mamoAddBox(ms.wood, 0, baseY+bodyH*0.5, 0, crateL-0.012, bodyH, crateW-0.012, xf)
	}

	// Horizontal timber slats along front (+Z) and back (-Z) faces
	slats := 3
	slatH := (bodyH - 0.024) / float64(slats)
	for i := 0; i < slats; i++ {
		sy := baseY + 0.012 + (float64(i)+0.5)*slatH
		mamoAddBox(ms.wood, 0, sy, crateW*0.5-0.002, crateL, slatH-0.007, 0.012, xf)
		mamoAddBox(ms.wood, 0, sy, -crateW*0.5+0.002, crateL, slatH-0.007, 0.012, xf)
	}

	// Vertical timber end battens
	for _, sx := range []float64{-crateL*0.5 + 0.028, crateL*0.5 - 0.028} {
		mamoAddBox(ms.wood, sx, baseY+bodyH*0.5, crateW*0.5+0.004, 0.044, bodyH, 0.012, xf)
		mamoAddBox(ms.wood, sx, baseY+bodyH*0.5, -crateW*0.5-0.004, 0.044, bodyH, 0.012, xf)
	}
	for _, sz := range []float64{-crateW*0.5 + 0.028, crateW*0.5 - 0.028} {
		mamoAddBox(ms.wood, -crateL*0.5-0.004, baseY+bodyH*0.5, sz, 0.012, bodyH, 0.044, xf)
		mamoAddBox(ms.wood, crateL*0.5+0.004, baseY+bodyH*0.5, sz, 0.012, bodyH, 0.044, xf)
	}

	// 8 heavy dark-steel L-shaped corner brackets
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			for _, yPos := range []float64{baseY + 0.026, baseY + bodyH - 0.026} {
				mamoAddBox(ms.hardware, sx*(crateL*0.5-0.026), yPos, sz*(crateW*0.5+0.011), 0.064, 0.044, 0.006, xf)
				mamoAddBox(ms.hardware, sx*(crateL*0.5+0.011), yPos, sz*(crateW*0.5-0.026), 0.006, 0.044, 0.064, xf)
			}
		}
	}

	// Front steel clasp hasps on +Z face
	for _, hx := range []float64{-0.16, 0.16} {
		mamoAddBox(ms.hardware, hx, baseY+bodyH-0.028, crateW*0.5+0.012, 0.032, 0.062, 0.008, xf)
		mamoAddBox(ms.hardware, hx, baseY+bodyH-0.040, crateW*0.5+0.020, 0.016, 0.018, 0.012, xf)
	}

	// Rear strap hinges on -Z face
	hingeY := baseY + bodyH
	hingeZ := -crateW*0.5 - 0.008
	for _, hx := range []float64{-0.18, 0.18} {
		mamoAddBox(ms.hardware, hx, hingeY-0.032, hingeZ, 0.034, 0.064, 0.008, xf)
		mamoAddCylinder(ms.hardware, hx-0.020, hingeY, hingeZ, 0.007, 0.007, 0.040, 8, true, true, xf.mul(mamoTranslate(hx, hingeY, hingeZ)).mul(mamoRotZ(-math.Pi*0.5)).mul(mamoTranslate(-hx, -hingeY, -hingeZ)))
	}

	// Rope side carry handles on -X and +X ends
	for _, side := range []float64{-1, 1} {
		endX := side * (crateL*0.5 + 0.008)
		anchorY := baseY + bodyH*0.56
		// Cleat mounts
		mamoAddBox(ms.hardware, endX, anchorY, -0.056, 0.014, 0.024, 0.022, xf)
		mamoAddBox(ms.hardware, endX, anchorY, 0.056, 0.014, 0.024, 0.022, xf)
		// Curved rope loop using 4 tube segments
		p0 := mamoVec3{endX + side*0.006, anchorY, -0.056}
		p1 := mamoVec3{endX + side*0.026, anchorY - 0.032, -0.036}
		p2 := mamoVec3{endX + side*0.030, anchorY - 0.044, 0.0}
		p3 := mamoVec3{endX + side*0.026, anchorY - 0.032, 0.036}
		p4 := mamoVec3{endX + side*0.006, anchorY, 0.056}
		mamoAddTubeSegment(ms.stencil, p0, p1, 0.0075, 8, xf)
		mamoAddTubeSegment(ms.stencil, p1, p2, 0.0075, 8, xf)
		mamoAddTubeSegment(ms.stencil, p2, p3, 0.0075, 8, xf)
		mamoAddTubeSegment(ms.stencil, p3, p4, 0.0075, 8, xf)
	}

	// Yellow stencil stripe & cargo band on front slat
	mamoAddBox(ms.stencil, 0, baseY+bodyH*0.50, crateW*0.5+0.006, crateL*0.44, 0.028, 0.003, xf)
	mamoAddBox(ms.stencil, 0, baseY+bodyH*0.50, -crateW*0.5-0.006, crateL*0.44, 0.028, 0.003, xf)

	// Hinged slatted wooden lid
	lidXF := xf
	if openLid {
		lidXF = xf.mul(mamoTranslate(0, hingeY, hingeZ)).mul(mamoRotX(-1.62)).mul(mamoTranslate(0, -hingeY, -hingeZ))
	}
	lidBaseY := baseY + bodyH
	mamoAddBox(ms.wood, 0, lidBaseY+lidH*0.42, 0, crateL+0.016, lidH*0.72, crateW+0.016, lidXF)
	// Top lid cross cleats
	for _, cx := range []float64{-0.22, 0.0, 0.22} {
		mamoAddBox(ms.wood, cx, lidBaseY+lidH*0.86, 0, 0.055, lidH*0.32, crateW+0.012, lidXF)
	}
	// Front latch plates on lid
	for _, hx := range []float64{-0.16, 0.16} {
		mamoAddBox(ms.hardware, hx, lidBaseY+lidH*0.42, crateW*0.5+0.012, 0.032, 0.028, 0.008, lidXF)
	}

	// Internal artillery shells / cartridges
	if rounds > 0 {
		if openLid {
			// Wooden interior cradle rack
			rackY := baseY + bodyH*0.38
			mamoAddBox(ms.wood, 0, rackY, 0, crateL-0.06, 0.016, crateW-0.06, xf)
			cols := 8
			rows := 3
			placed := 0
			for r := 0; r < rows && placed < rounds; r++ {
				for c := 0; c < cols && placed < rounds; c++ {
					rx := -0.23 + float64(c)*0.066 + rng.rangeF(-0.003, 0.003)
					rz := -0.092 + float64(r)*0.092 + rng.rangeF(-0.003, 0.003)
					cXF := xf.mul(mamoTranslate(rx, rackY+0.008, rz)).mul(mamoRotY(rng.rangeF(0, 2*math.Pi)))
					mamoAddCartridge(ms.brass, ms.copper, nil, cXF, 1.85, false)
					placed++
				}
			}
		} else if addLooseWhenClosed {
			nTop := rounds
			if nTop > 6 {
				nTop = 6
			}
			for i := 0; i < nTop; i++ {
				rx := -0.15 + float64(i)*0.060 + rng.rangeF(-0.004, 0.004)
				rz := crateW*0.5 + 0.055 + rng.rangeF(-0.008, 0.008)
				cXF := xf.mul(mamoTranslate(rx, 0, rz)).mul(mamoRotY(rng.rangeF(0, 2*math.Pi)))
				mamoAddCartridge(ms.brass, ms.copper, nil, cXF, 1.55, false)
			}
		}
	}
}

// mamoAddDrapedBelt places n linked brass cartridges along a smooth 3D curve from start over lip down onto ground.
func mamoAddDrapedBelt(ms *mamoMeshSet, pts []mamoVec3, n int, scale float64, xf mamoXF) {
	if n <= 0 || len(pts) < 2 {
		return
	}
	// Sample polyline by arc length
	cum := make([]float64, len(pts))
	for i := 1; i < len(pts); i++ {
		cum[i] = cum[i-1] + pts[i].sub(pts[i-1]).len()
	}
	totalLen := cum[len(cum)-1]
	if totalLen < 1e-6 {
		return
	}

	sample := func(s float64) (mamoVec3, mamoVec3) {
		if s <= 0 {
			return pts[0], pts[1].sub(pts[0]).norm()
		}
		if s >= totalLen {
			k := len(pts) - 1
			return pts[k], pts[k].sub(pts[k-1]).norm()
		}
		for i := 1; i < len(pts); i++ {
			if s <= cum[i] {
				seg := cum[i] - cum[i-1]
				t := 0.0
				if seg > 1e-9 {
					t = (s - cum[i-1]) / seg
				}
				pos := pts[i-1].add(pts[i].sub(pts[i-1]).mul(t))
				tan := pts[i].sub(pts[i-1]).norm()
				return pos, tan
			}
		}
		k := len(pts) - 1
		return pts[k], pts[k].sub(pts[k-1]).norm()
	}

	for i := 0; i < n; i++ {
		frac := 0.5
		if n > 1 {
			frac = float64(i) / float64(n-1)
		}
		pos, tan := sample(frac * totalLen)
		// Cartridge points perpendicular to belt path (roughly +X or outward from curve tangent)
		cartDir := tan.cross(mamoVec3{0, 1, 0})
		if cartDir.len() < 1e-4 {
			cartDir = mamoVec3{1, 0, 0}
		}
		cartDir = cartDir.norm()
		// Center cartridge along its length so belt runs through its middle
		cartOrigin := pos.sub(cartDir.mul(0.036 * scale))
		local := mamoBasisFromUp(cartOrigin, cartDir, tan)
		mamoAddCartridge(ms.brass, ms.copper, ms.hardware, xf.mul(local), scale, true)
	}
}

// -----------------------------------------------------------------------------
// 6 Preset Builders
// -----------------------------------------------------------------------------

func mamoBuildPresetCan(ms *mamoMeshSet, opts mamoOptions, rng *mamoRNG) {
	mamoBuildAmmoCan(ms, mamoIdentity(), opts.Open, opts.Rounds, rng, true)
}

func mamoBuildPresetCrate(ms *mamoMeshSet, opts mamoOptions, rng *mamoRNG) {
	mamoBuildWoodCrate(ms, mamoIdentity(), opts.Open, opts.Rounds, rng, true)
}

func mamoBuildPresetOpen(ms *mamoMeshSet, opts mamoOptions, rng *mamoRNG) {
	// Always open resupply box overflowing with curved magazines and a draped brass belt
	mamoBuildAmmoCan(ms, mamoIdentity(), true, 0, rng, false)

	// 3 curved rifle magazines tucked into left side of open cavity
	for i := 0; i < 3; i++ {
		mx := -0.095 + float64(i)*0.034
		mz := -0.012 + rng.rangeF(-0.008, 0.008)
		magXF := mamoTranslate(mx, 0.055, mz).mul(mamoRotY(0.18 + rng.rangeF(-0.08, 0.08))).mul(mamoRotZ(-0.14))
		mamoAddRifleMag(ms.body, ms.hardware, ms.brass, ms.copper, magXF)
	}

	// Draped brass bullet belt spilling from right half over front +Z lip onto y=0
	if opts.Rounds > 0 {
		beltRounds := opts.Rounds
		looseRounds := 0
		if beltRounds > 14 {
			looseRounds = beltRounds - 14
			beltRounds = 14
		}
		curve := []mamoVec3{
			{0.055, 0.145, -0.025},
			{0.060, 0.184, 0.035},
			{0.062, 0.182, 0.084},
			{0.066, 0.115, 0.104},
			{0.072, 0.042, 0.122},
			{0.082, 0.012, 0.162},
			{0.095, 0.010, 0.210},
		}
		mamoAddDrapedBelt(ms, curve, beltRounds, 0.95, mamoIdentity())

		// Extra loose standing/tipped brass cartridges inside & beside the box
		for i := 0; i < looseRounds; i++ {
			rx := -0.04 + float64(i%5)*0.028 + rng.rangeF(-0.003, 0.003)
			rz := 0.13 + float64(i/5)*0.032 + rng.rangeF(-0.004, 0.004)
			cXF := mamoTranslate(rx, 0, rz).mul(mamoRotY(rng.rangeF(0, 2*math.Pi)))
			mamoAddCartridge(ms.brass, ms.copper, nil, cXF, 0.98, false)
		}
	}
}

func mamoBuildPresetBelted(ms *mamoMeshSet, opts mamoOptions, rng *mamoRNG) {
	const (
		boxL = 0.24
		boxW = 0.125
		boxH = 0.195
	)

	// Bottom mounting rail resting on y=0
	mamoAddBox(ms.hardware, 0, 0.008, 0, boxL*0.62, 0.016, boxW*0.66, mamoIdentity())

	// Compact ribbed SAW/LMG polymer ammo drum/box body
	mamoAddBeveledBox(ms.body, 0, 0.016+boxH*0.44, 0, boxL, boxH*0.88, boxW, 0.014, mamoIdentity())

	// Angled upper feed-chute shoulder
	mamoAddBeveledBox(ms.body, 0.025, 0.016+boxH*0.86, 0, boxL*0.62, 0.036, boxW*0.82, 0.010, mamoIdentity())

	// Ribbed polymer grip grooves on both sides
	for i := 0; i < 4; i++ {
		rx := -0.068 + float64(i)*0.044
		mamoAddBox(ms.hardware, rx, 0.096, boxW*0.5+0.003, 0.014, 0.105, 0.006, mamoIdentity())
		mamoAddBox(ms.hardware, rx, 0.096, -boxW*0.5-0.003, 0.014, 0.105, 0.006, mamoIdentity())
	}

	// Front latch tab & quick-release clip
	mamoAddBox(ms.hardware, -boxL*0.5-0.006, 0.115, 0, 0.014, 0.056, 0.036, mamoIdentity())
	mamoAddBox(ms.hardware, boxL*0.5+0.005, 0.140, 0, 0.012, 0.038, 0.042, mamoIdentity())

	// Yellow stencil caliber band
	mamoAddBox(ms.stencil, 0, 0.148, boxW*0.5+0.002, boxL*0.58, 0.018, 0.003, mamoIdentity())
	mamoAddBox(ms.stencil, 0, 0.148, -boxW*0.5-0.002, boxL*0.58, 0.018, 0.003, mamoIdentity())

	// Top feed throat & hinged feed cover flap
	throatY := 0.016 + boxH*0.95
	mamoAddBox(ms.hardware, 0.025, throatY, 0, 0.088, 0.016, 0.072, mamoIdentity())
	flapXF := mamoIdentity()
	if opts.Open {
		flapXF = mamoTranslate(-0.018, throatY+0.008, 0).mul(mamoRotZ(1.65)).mul(mamoTranslate(0.018, -(throatY + 0.008), 0))
	}
	mamoAddBox(ms.body, 0.025, throatY+0.012, 0, 0.092, 0.009, 0.078, flapXF)

	// Draped linked brass bullet belt hanging from feed throat over +Z side down onto y=0
	if opts.Rounds > 0 {
		beltPts := []mamoVec3{
			{0.025, throatY + 0.012, 0.005},
			{0.028, throatY + 0.026, 0.048},
			{0.032, throatY - 0.008, 0.082},
			{0.036, 0.128, 0.098 + rng.rangeF(-0.004, 0.004)},
			{0.040, 0.062, 0.112 + rng.rangeF(-0.004, 0.004)},
			{0.044, 0.014, 0.148},
			{0.052, 0.010, 0.215},
		}
		mamoAddDrapedBelt(ms, beltPts, opts.Rounds, 0.92, mamoIdentity())
	}
}

func mamoBuildPresetSciFi(ms *mamoMeshSet, opts mamoOptions, rng *mamoRNG) {
	const (
		packL = 0.34
		packW = 0.22
		packH = 0.155
	)

	// 4 rubberized/metal shock feet resting on y=0
	for _, sx := range []float64{-packL * 0.38, packL * 0.38} {
		for _, sz := range []float64{-packW * 0.36, packW * 0.36} {
			mamoAddBeveledBox(ms.hardware, sx, 0.009, sz, 0.056, 0.018, 0.044, 0.008, mamoIdentity())
		}
	}

	baseY := 0.016
	if opts.Open {
		// Open-top armored chassis revealing internal plasma cell bay
		mamoAddHollowBox(ms.body, 0, baseY, 0, packL, packH, packW, 0.020, 0.018, mamoIdentity())
	} else {
		mamoAddBeveledBox(ms.body, 0, baseY+packH*0.5, 0, packL, packH, packW, 0.024, mamoIdentity())
	}

	// Armored corner bumper ribs
	for _, sx := range []float64{-packL * 0.44, packL * 0.44} {
		mamoAddBox(ms.hardware, sx, baseY+packH*0.5, 0, 0.028, packH+0.008, packW+0.010, mamoIdentity())
	}

	// Recessed side viewport frames & glowing plasma conduit tubes
	for _, side := range []float64{-1, 1} {
		zOut := side * (packW*0.5 + 0.004)
		mamoAddBox(ms.hardware, 0, baseY+packH*0.52, zOut, 0.19, 0.056, 0.010, mamoIdentity())
		// Glowing plasma tube bar inside viewport
		mamoAddBox(ms.emissive, 0, baseY+packH*0.52, zOut+side*0.004, 0.165, 0.028, 0.006, mamoIdentity())
		// Hazard accent stripe below viewport
		mamoAddBox(ms.stencil, 0, baseY+0.024, zOut+side*0.001, 0.17, 0.010, 0.004, mamoIdentity())
	}

	// Dual heavy magnetic side latches on -X and +X ends
	for _, side := range []float64{-1, 1} {
		xOut := side * (packL*0.5 + 0.008)
		mamoAddBox(ms.hardware, xOut, baseY+packH*0.55, 0, 0.018, 0.072, 0.082, mamoIdentity())
		mamoAddBox(ms.emissive, xOut+side*0.008, baseY+packH*0.55, 0, 0.005, 0.040, 0.016, mamoIdentity())
	}

	// Clamshell top armored hatch
	hingeZ := -packW * 0.5
	hingeY := baseY + packH
	lidXF := mamoIdentity()
	if opts.Open {
		lidXF = mamoTranslate(0, hingeY, hingeZ).mul(mamoRotX(-1.55)).mul(mamoTranslate(0, -hingeY, -hingeZ))
	}
	mamoAddBeveledBox(ms.body, 0, hingeY+0.016, 0, packL-0.018, 0.032, packW-0.018, 0.018, lidXF)

	// Top recessed carry rail bar
	mamoAddBox(ms.hardware, -0.075, hingeY+0.042, 0, 0.018, 0.024, 0.036, lidXF)
	mamoAddBox(ms.hardware, 0.075, hingeY+0.042, 0, 0.018, 0.024, 0.036, lidXF)
	mamoAddBox(ms.hardware, 0, hingeY+0.052, 0, 0.175, 0.012, 0.024, lidXF)

	// Top charge-level emissive indicator bar segments
	bars := 5
	if opts.Rounds == 0 {
		bars = 1
	} else if opts.Rounds < 12 {
		bars = 3
	}
	for i := 0; i < bars; i++ {
		bx := -0.068 + float64(i)*0.034
		mamoAddBox(ms.emissive, bx, hingeY+0.034, packW*0.30, 0.024, 0.006, 0.016, lidXF)
	}

	// Internal rack of cylindrical glowing plasma energy cells (visible when open)
	if opts.Open && opts.Rounds > 0 {
		cells := opts.Rounds
		if cells > 8 {
			cells = 8
		}
		cols := 4
		rackY := baseY + 0.022
		mamoAddBox(ms.hardware, 0, rackY, 0, packL-0.052, 0.010, packW-0.052, mamoIdentity())
		for i := 0; i < cells; i++ {
			col := i % cols
			row := i / cols
			cx := -0.096 + float64(col)*0.064 + rng.rangeF(-0.001, 0.001)
			cz := -0.038 + float64(row)*0.076 + rng.rangeF(-0.001, 0.001)
			cellXF := mamoTranslate(cx, rackY+0.005, cz)
			// Brass bottom contact cap
			mamoAddCylinder(ms.brass, 0, 0, 0, 0.020, 0.020, 0.014, 12, true, true, cellXF)
			// Glowing plasma core cylinder
			mamoAddCylinder(ms.emissive, 0, 0.014, 0, 0.017, 0.017, 0.088, 12, false, false, cellXF)
			// Copper top electrode cap & hardware ring
			mamoAddCylinder(ms.copper, 0, 0.102, 0, 0.020, 0.016, 0.016, 12, true, true, cellXF)
			mamoAddCylinder(ms.hardware, 0, 0.052, 0, 0.021, 0.021, 0.010, 12, true, true, cellXF)
		}
	} else if !opts.Open && opts.Rounds > 0 {
		// External docked mini-cell / brass power contacts on front rim so -rounds changes geometry
		nContacts := opts.Rounds
		if nContacts > 6 {
			nContacts = 6
		}
		for i := 0; i < nContacts; i++ {
			cx := -0.075 + float64(i)*0.030
			mamoAddCylinder(ms.brass, cx, baseY+0.018, packW*0.5+0.008, 0.006, 0.006, 0.014, 8, true, true, mamoIdentity())
		}
	}
}

func mamoBuildPresetStack(ms *mamoMeshSet, opts mamoOptions, rng *mamoRNG) {
	const (
		palL = 0.78
		palW = 0.58
		palH = 0.090
	)

	// Compact slatted wooden pallet resting cleanly on y=0
	// 3 stringer beams
	for _, sz := range []float64{-palW * 0.42, 0, palW * 0.42} {
		mamoAddBox(ms.wood, 0, 0.034, sz, palL, 0.068, 0.056, mamoIdentity())
	}
	// 5 top deck boards
	for i := 0; i < 5; i++ {
		bz := -palW*0.42 + float64(i)*(palW*0.84/4.0)
		mamoAddBox(ms.wood, 0, 0.079, bz, palL, 0.022, 0.086, mamoIdentity())
	}

	// Wooden ammo crate on the rear half of the pallet
	crateXF := mamoTranslate(-0.04, palH, -0.09).mul(mamoRotY(rng.rangeF(-0.04, 0.04)))
	mamoBuildWoodCrate(ms, crateXF, false, 0, rng, false)

	// Two steel ammo cans side by side in front of the crate
	can1XF := mamoTranslate(-0.18, palH, 0.175).mul(mamoRotY(rng.rangeF(-0.08, 0.08)))
	mamoBuildAmmoCan(ms, can1XF, false, 0, rng, false)

	can2XF := mamoTranslate(0.16, palH, 0.175).mul(mamoRotY(0.12 + rng.rangeF(-0.06, 0.06)))
	mamoBuildAmmoCan(ms, can2XF, false, 0, rng, false)

	// Third steel ammo can stacked on top of the wooden crate (opened if -open)
	crateTopY := palH + 0.281
	can3XF := mamoTranslate(0.02, crateTopY, -0.08).mul(mamoRotY(-0.22 + rng.rangeF(-0.06, 0.06)))
	mamoBuildAmmoCan(ms, can3XF, opts.Open, opts.Rounds, rng, true)
}

// -----------------------------------------------------------------------------
// Material Palette, Scene Assembly, and Atomic GLB Export
// -----------------------------------------------------------------------------

func mamoBuildScene(opts mamoOptions) (*scenemodel.Built, mamoReport, error) {
	finish := opts.Finish
	if finish == "" {
		finish = mamoDefaultFinishForPreset(opts.Preset)
	}
	effectiveOpen := opts.Open || opts.Preset == "open"
	effectiveOpts := opts
	effectiveOpts.Finish = finish
	effectiveOpts.Open = effectiveOpen

	rng := mamoNewRNG(opts.Seed)
	ms := mamoNewMeshSet()

	switch effectiveOpts.Preset {
	case "can":
		mamoBuildPresetCan(ms, effectiveOpts, rng)
	case "crate":
		mamoBuildPresetCrate(ms, effectiveOpts, rng)
	case "open":
		mamoBuildPresetOpen(ms, effectiveOpts, rng)
	case "belted":
		mamoBuildPresetBelted(ms, effectiveOpts, rng)
	case "scifi":
		mamoBuildPresetSciFi(ms, effectiveOpts, rng)
	case "stack":
		mamoBuildPresetStack(ms, effectiveOpts, rng)
	default:
		return nil, mamoReport{}, fmt.Errorf("gen mesh ammobox: unknown style %q", effectiveOpts.Preset)
	}

	// Apply uniform scale and ground cleanly onto y=0
	scaleF := float32(effectiveOpts.Scale)
	minY := float32(math.Inf(1))
	for _, sub := range ms.all() {
		for i := range sub.positions {
			sub.positions[i].X *= scaleF
			sub.positions[i].Y *= scaleF
			sub.positions[i].Z *= scaleF
			if sub.positions[i].Y < minY {
				minY = sub.positions[i].Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) && minY != 0 {
		for _, sub := range ms.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= minY
			}
		}
	}

	// Material definitions based on finish
	var bodyCol math3d.Vec4
	var bodyRough, bodyMetal float32
	switch finish {
	case "olive":
		bodyCol = math3d.Vec4{X: 0.275, Y: 0.325, Z: 0.212, W: 1.0}
		bodyRough, bodyMetal = 0.52, 0.45
	case "tan":
		bodyCol = math3d.Vec4{X: 0.620, Y: 0.545, Z: 0.404, W: 1.0}
		bodyRough, bodyMetal = 0.55, 0.38
	case "wood":
		bodyCol = math3d.Vec4{X: 0.431, Y: 0.322, Z: 0.212, W: 1.0}
		bodyRough, bodyMetal = 0.78, 0.0
	case "black":
		bodyCol = math3d.Vec4{X: 0.137, Y: 0.149, Z: 0.161, W: 1.0}
		bodyRough, bodyMetal = 0.48, 0.52
	case "scifi":
		bodyCol = math3d.Vec4{X: 0.169, Y: 0.200, Z: 0.239, W: 1.0}
		bodyRough, bodyMetal = 0.32, 0.78
	}

	woodCol := math3d.Vec4{X: 0.482, Y: 0.357, Z: 0.227, W: 1.0}
	if finish == "tan" {
		woodCol = math3d.Vec4{X: 0.565, Y: 0.455, Z: 0.310, W: 1.0}
	} else if finish == "olive" {
		woodCol = math3d.Vec4{X: 0.420, Y: 0.345, Z: 0.220, W: 1.0}
	} else if finish == "black" || finish == "scifi" {
		woodCol = math3d.Vec4{X: 0.240, Y: 0.210, Z: 0.180, W: 1.0}
	}

	hwCol := math3d.Vec4{X: 0.157, Y: 0.173, Z: 0.188, W: 1.0}
	hwRough, hwMetal := float32(0.38), float32(0.86)
	if finish == "scifi" {
		hwCol = math3d.Vec4{X: 0.231, Y: 0.263, Z: 0.302, W: 1.0}
		hwRough, hwMetal = 0.28, 0.90
	}

	emissiveCol := math3d.Vec4{X: 0.157, Y: 0.784, Z: 1.0, W: 1.0} // plasma cyan-blue
	if finish == "tan" || finish == "wood" {
		emissiveCol = math3d.Vec4{X: 1.0, Y: 0.612, Z: 0.157, W: 1.0} // amber plasma
	}

	type partDef struct {
		sub *mamoSubmesh
		mat scenemodel.Material
	}
	defs := []partDef{
		{
			sub: ms.body,
			mat: scenemodel.Material{
				Name:      "ammobox_body",
				BaseColor: bodyCol,
				Roughness: bodyRough,
				Metallic:  bodyMetal,
			},
		},
		{
			sub: ms.wood,
			mat: scenemodel.Material{
				Name:      "ammobox_wood",
				BaseColor: woodCol,
				Roughness: 0.80,
				Metallic:  0.0,
			},
		},
		{
			sub: ms.hardware,
			mat: scenemodel.Material{
				Name:      "ammobox_hardware",
				BaseColor: hwCol,
				Roughness: hwRough,
				Metallic:  hwMetal,
			},
		},
		{
			sub: ms.brass,
			mat: scenemodel.Material{
				Name:      "ammobox_brass",
				BaseColor: math3d.Vec4{X: 0.831, Y: 0.686, Z: 0.282, W: 1.0},
				Roughness: 0.24,
				Metallic:  0.92,
			},
		},
		{
			sub: ms.copper,
			mat: scenemodel.Material{
				Name:      "ammobox_copper",
				BaseColor: math3d.Vec4{X: 0.722, Y: 0.388, Z: 0.208, W: 1.0},
				Roughness: 0.26,
				Metallic:  0.88,
			},
		},
		{
			sub: ms.stencil,
			mat: scenemodel.Material{
				Name:      "ammobox_stencil",
				BaseColor: math3d.Vec4{X: 0.851, Y: 0.698, Z: 0.196, W: 1.0},
				Roughness: 0.62,
				Metallic:  0.08,
			},
		},
		{
			sub: ms.emissive,
			mat: scenemodel.Material{
				Name:      "ammobox_emissive",
				BaseColor: emissiveCol,
				Roughness: 0.14,
				Metallic:  0.0,
				Emissive: math3d.Vec3{
					X: emissiveCol.X * mamoEmissiveMul,
					Y: emissiveCol.Y * mamoEmissiveMul,
					Z: emissiveCol.Z * mamoEmissiveMul,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(defs))
	matNames := make([]string, 0, len(defs))
	for _, d := range defs {
		if len(d.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: d.sub.positions,
				Normals:   d.sub.normals,
				UVs:       d.sub.uvs,
				Indices:   authorwinding.WithArea(d.sub.positions, d.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   d.mat,
		})
		matNames = append(matNames, d.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "ammobox_" + effectiveOpts.Preset
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mamoReport{}, fmt.Errorf("gen mesh ammobox: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := mamoReport{
		Preset:    effectiveOpts.Preset,
		Finish:    effectiveOpts.Finish,
		Scale:     effectiveOpts.Scale,
		Open:      effectiveOpts.Open,
		Rounds:    effectiveOpts.Rounds,
		Seed:      effectiveOpts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mamoCleanVec3(bMin),
		BoundsMax: mamoCleanVec3(bMax),
	}
	return built, rep, nil
}

func mamoCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mamoWriteGLB(outPath string, opts mamoOptions) (mamoReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mamoReport{}, errors.New("gen mesh ammobox: output path is required")
	}

	built, rep, err := mamoBuildScene(opts)
	if err != nil {
		return mamoReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mamoReport{}, fmt.Errorf("gen mesh ammobox: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mamoReport{}, fmt.Errorf("gen mesh ammobox: mkdir: %w", err)
	}
	if err := mamoWriteFileAtomic(outPath, glbBytes); err != nil {
		return mamoReport{}, fmt.Errorf("gen mesh ammobox: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mamoWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshammobox-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
