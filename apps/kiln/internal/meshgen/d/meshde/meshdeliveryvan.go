package meshde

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
	mdlvnDefaultStyle = "courier"
	mdlvnDefaultSeed  = int64(1)
	mdlvnWheelSegs    = 20
	mdlvnTubeSegs     = 12
)

var MeshdeliveryvanCommand = &clikit.Command{
	Name:    "meshdeliveryvan",
	Summary: "Generate procedural commercial delivery van GLBs (courier, box, camper)",
	Define:  mdlvnDefine,
}

type mdlvnOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	open   bool
	lit    bool
	seed   int64
}

type mdlvnReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      bool       `json:"open"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdlvnResult struct {
	clikit.Result
	mdlvnReport
}

func mdlvnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdlvnDefaultStyle, "delivery van `style`: courier (high-roof parcel van), box (cutaway freight box), or camper (overland conversion)")
	fs.Float64Var(&width, "width", 0, "optional target width along X in `meters` (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "optional target depth along Z in `meters` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "optional target height along Y in `meters` (0 uses style default)")
	clikit.OpenSwitchVar(fs, &open, "open", false, "open `fraction`, 0 or 1: open rear barn doors, sliding side door, awning, or hydraulic liftgate to expose cargo")
	fs.BoolVar(&lit, "lit", true, "enable glowing LED headlights, taillights, and roof clearance marker lights")
	fs.Int64Var(&seed, "seed", mdlvnDefaultSeed, "deterministic PRNG `seed` for parcel stack layout and wheel tread phase")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh deliveryvan takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh deliveryvan needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "courier", "box", "camper":
		default:
			return clikit.Usagef("-style must be courier, box, or camper, got %q", style)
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

		opts := mdlvnOptions{
			style:  style,
			width:  width,
			depth:  depth,
			height: height,
			open:   open,
			lit:    lit,
			seed:   seed,
		}

		rep, err := mdlvnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdlvnResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshdeliveryvan"},
			mdlvnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, open=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mdlvnVec3 struct {
	x, y, z float64
}

func mdlvnAdd3(a, b mdlvnVec3) mdlvnVec3 {
	return mdlvnVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mdlvnSub3(a, b mdlvnVec3) mdlvnVec3 {
	return mdlvnVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mdlvnScale3(v mdlvnVec3, s float64) mdlvnVec3 {
	return mdlvnVec3{v.x * s, v.y * s, v.z * s}
}

func mdlvnDot3(a, b mdlvnVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mdlvnCross3(a, b mdlvnVec3) mdlvnVec3 {
	return mdlvnVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mdlvnLen3(v mdlvnVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mdlvnNormalize3(v mdlvnVec3) mdlvnVec3 {
	l := mdlvnLen3(v)
	if l < 1e-12 {
		return mdlvnVec3{0, 1, 0}
	}
	return mdlvnVec3{v.x / l, v.y / l, v.z / l}
}

func mdlvnRotY(v mdlvnVec3, rad float64) mdlvnVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mdlvnVec3{
		x: v.x*c + v.z*s,
		y: v.y,
		z: -v.x*s + v.z*c,
	}
}

func mdlvnBasisFromDir(dir, hint mdlvnVec3) (mdlvnVec3, mdlvnVec3, mdlvnVec3) {
	d := mdlvnNormalize3(dir)
	h := hint
	if math.Abs(mdlvnDot3(d, mdlvnNormalize3(h))) > 0.94 {
		h = mdlvnVec3{1, 0, 0}
		if math.Abs(d.x) > 0.94 {
			h = mdlvnVec3{0, 0, 1}
		}
	}
	u := mdlvnNormalize3(mdlvnCross3(h, d))
	v := mdlvnNormalize3(mdlvnCross3(d, u))
	return u, v, d
}

// mdlvnRNG is a deterministic splitmix64 PRNG so geometry is identical across architectures.
type mdlvnRNG struct {
	state uint64
}

func mdlvnNewRNG(seed int64) *mdlvnRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mdlvnRNG{state: s}
}

func (r *mdlvnRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdlvnRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mdlvnRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// mdlvnSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mdlvnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mdlvnSubmesh) addVertex(p, n mdlvnVec3, u, v float64) uint32 {
	n = mdlvnNormalize3(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdlvnSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mdlvnSubmesh) addQuad(p0, p1, p2, p3, n mdlvnVec3, uScale, vScale float64) {
	e1 := mdlvnSub3(p1, p0)
	e2 := mdlvnSub3(p2, p0)
	if mdlvnDot3(mdlvnCross3(e1, e2), n) < 0 {
		p1, p3 = p3, p1
	}
	v0 := m.addVertex(p0, n, 0, 0)
	v1 := m.addVertex(p1, n, uScale, 0)
	v2 := m.addVertex(p2, n, uScale, vScale)
	v3 := m.addVertex(p3, n, 0, vScale)
	m.addTri(v0, v1, v2)
	m.addTri(v0, v2, v3)
}

func (m *mdlvnSubmesh) translateY(dy float64) {
	fdy := float32(dy)
	for i := range m.positions {
		m.positions[i].Y += fdy
	}
}

func (m *mdlvnSubmesh) scaleAxes(sx, sy, sz float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range m.positions {
		m.positions[i].X = float32(float64(m.positions[i].X) * sx)
		m.positions[i].Y = float32(float64(m.positions[i].Y) * sy)
		m.positions[i].Z = float32(float64(m.positions[i].Z) * sz)

		n := mdlvnNormalize3(mdlvnVec3{
			x: float64(m.normals[i].X) * invX,
			y: float64(m.normals[i].Y) * invY,
			z: float64(m.normals[i].Z) * invZ,
		})
		m.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	}
}

type mdlvnMaterials struct {
	body      *mdlvnSubmesh
	accent    *mdlvnSubmesh
	trim      *mdlvnSubmesh
	metal     *mdlvnSubmesh
	glass     *mdlvnSubmesh
	cargo     *mdlvnSubmesh
	solar     *mdlvnSubmesh
	headlight *mdlvnSubmesh
	taillight *mdlvnSubmesh
	marker    *mdlvnSubmesh
}

func mdlvnNewMaterials() *mdlvnMaterials {
	return &mdlvnMaterials{
		body:      &mdlvnSubmesh{},
		accent:    &mdlvnSubmesh{},
		trim:      &mdlvnSubmesh{},
		metal:     &mdlvnSubmesh{},
		glass:     &mdlvnSubmesh{},
		cargo:     &mdlvnSubmesh{},
		solar:     &mdlvnSubmesh{},
		headlight: &mdlvnSubmesh{},
		taillight: &mdlvnSubmesh{},
		marker:    &mdlvnSubmesh{},
	}
}

func (m *mdlvnMaterials) all() []*mdlvnSubmesh {
	return []*mdlvnSubmesh{
		m.body, m.accent, m.trim, m.metal, m.glass,
		m.cargo, m.solar, m.headlight, m.taillight, m.marker,
	}
}

func (m *mdlvnMaterials) bounds() ([3]float64, [3]float64, bool) {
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
	if !hasVerts {
		return [3]float64{}, [3]float64{}, false
	}
	return bMin, bMax, true
}

// mdlvnAddBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mdlvnAddBox(sub *mdlvnSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	sub.addQuad(mdlvnVec3{x1, y0, z1}, mdlvnVec3{x1, y0, z0}, mdlvnVec3{x1, y1, z0}, mdlvnVec3{x1, y1, z1}, mdlvnVec3{1, 0, 0}, sz, sy)
	sub.addQuad(mdlvnVec3{x0, y0, z0}, mdlvnVec3{x0, y0, z1}, mdlvnVec3{x0, y1, z1}, mdlvnVec3{x0, y1, z0}, mdlvnVec3{-1, 0, 0}, sz, sy)
	sub.addQuad(mdlvnVec3{x0, y1, z1}, mdlvnVec3{x1, y1, z1}, mdlvnVec3{x1, y1, z0}, mdlvnVec3{x0, y1, z0}, mdlvnVec3{0, 1, 0}, sx, sz)
	sub.addQuad(mdlvnVec3{x0, y0, z0}, mdlvnVec3{x1, y0, z0}, mdlvnVec3{x1, y0, z1}, mdlvnVec3{x0, y0, z1}, mdlvnVec3{0, -1, 0}, sx, sz)
	sub.addQuad(mdlvnVec3{x0, y0, z1}, mdlvnVec3{x1, y0, z1}, mdlvnVec3{x1, y1, z1}, mdlvnVec3{x0, y1, z1}, mdlvnVec3{0, 0, 1}, sx, sy)
	sub.addQuad(mdlvnVec3{x1, y0, z0}, mdlvnVec3{x0, y0, z0}, mdlvnVec3{x0, y1, z0}, mdlvnVec3{x1, y1, z0}, mdlvnVec3{0, 0, -1}, sx, sy)
}

// mdlvnAddOrientedBox appends a box centered at c with orthonormal basis (ax, ay, az).
func mdlvnAddOrientedBox(sub *mdlvnSubmesh, c, ax, ay, az mdlvnVec3, sx, sy, sz float64) {
	ax = mdlvnNormalize3(ax)
	ay = mdlvnNormalize3(ay)
	az = mdlvnNormalize3(az)
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	pt := func(ux, uy, uz float64) mdlvnVec3 {
		return mdlvnVec3{
			x: c.x + ax.x*ux + ay.x*uy + az.x*uz,
			y: c.y + ax.y*ux + ay.y*uy + az.y*uz,
			z: c.z + ax.z*ux + ay.z*uy + az.z*uz,
		}
	}

	sub.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), ax, sz, sy)
	sub.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), mdlvnScale3(ax, -1), sz, sy)
	sub.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), ay, sx, sz)
	sub.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), mdlvnScale3(ay, -1), sx, sz)
	sub.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), az, sx, sy)
	sub.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), mdlvnScale3(az, -1), sx, sy)
}

// mdlvnAddRotYBox appends a box centered at (cx, cy, cz) rotated around Y by yawRad.
func mdlvnAddRotYBox(sub *mdlvnSubmesh, cx, cy, cz, sx, sy, sz, yawRad float64) {
	ax := mdlvnRotY(mdlvnVec3{1, 0, 0}, yawRad)
	ay := mdlvnVec3{0, 1, 0}
	az := mdlvnRotY(mdlvnVec3{0, 0, 1}, yawRad)
	mdlvnAddOrientedBox(sub, mdlvnVec3{cx, cy, cz}, ax, ay, az, sx, sy, sz)
}

// mdlvnAddExtrudedProfileX extrudes a convex/closed 2D (z, y) polygon along X from x0 to x1.
// Points must be ordered counter-clockwise in the (Z, Y) plane (Z right, Y up).
func mdlvnAddExtrudedProfileX(sub *mdlvnSubmesh, x0, x1 float64, pts [][2]float64) {
	n := len(pts)
	if n < 3 || x1 <= x0 {
		return
	}
	w := x1 - x0
	// Side walls along the perimeter.
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		z0, y0 := pts[i][0], pts[i][1]
		z1, y1 := pts[j][0], pts[j][1]
		dz, dy := z1-z0, y1-y0
		segLen := math.Hypot(dz, dy)
		if segLen < 1e-9 {
			continue
		}
		// Outward normal in (Z, Y) for CCW polygon is (dy, -dz).
		ny := -dz / segLen
		nz := dy / segLen
		norm := mdlvnVec3{0, ny, nz}
		sub.addQuad(
			mdlvnVec3{x0, y0, z0},
			mdlvnVec3{x1, y0, z0},
			mdlvnVec3{x1, y1, z1},
			mdlvnVec3{x0, y1, z1},
			norm, w, segLen,
		)
	}

	// End caps at x0 (-X) and x1 (+X) using centroid fan (valid for star-shaped/convex profiles).
	var cz, cy float64
	for _, p := range pts {
		cz += p[0]
		cy += p[1]
	}
	cz /= float64(n)
	cy /= float64(n)

	cRight := sub.addVertex(mdlvnVec3{x1, cy, cz}, mdlvnVec3{1, 0, 0}, cz, cy)
	cLeft := sub.addVertex(mdlvnVec3{x0, cy, cz}, mdlvnVec3{-1, 0, 0}, cz, cy)
	rVerts := make([]uint32, n)
	lVerts := make([]uint32, n)
	for i, p := range pts {
		rVerts[i] = sub.addVertex(mdlvnVec3{x1, p[1], p[0]}, mdlvnVec3{1, 0, 0}, p[0], p[1])
		lVerts[i] = sub.addVertex(mdlvnVec3{x0, p[1], p[0]}, mdlvnVec3{-1, 0, 0}, p[0], p[1])
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		// Verify winding for +X face: cross(p_i - c, p_j - c).x
		e1 := mdlvnVec3{0, pts[i][1] - cy, pts[i][0] - cz}
		e2 := mdlvnVec3{0, pts[j][1] - cy, pts[j][0] - cz}
		if mdlvnCross3(e1, e2).x >= 0 {
			sub.addTri(cRight, rVerts[i], rVerts[j])
			sub.addTri(cLeft, lVerts[j], lVerts[i])
		} else {
			sub.addTri(cRight, rVerts[j], rVerts[i])
			sub.addTri(cLeft, lVerts[i], lVerts[j])
		}
	}
}

// mdlvnAddCylinder appends a closed cylinder from p0 to p1 with radii r0 and r1.
func mdlvnAddCylinder(sub *mdlvnSubmesh, p0, p1 mdlvnVec3, r0, r1 float64, segs int, phase float64) {
	axis := mdlvnSub3(p1, p0)
	length := mdlvnLen3(axis)
	if length < 1e-7 || segs < 3 {
		return
	}
	u, v, d := mdlvnBasisFromDir(axis, mdlvnVec3{0, 1, 0})
	slope := (r0 - r1) / length

	for i := 0; i < segs; i++ {
		a0 := phase + 2*math.Pi*float64(i)/float64(segs)
		a1 := phase + 2*math.Pi*float64(i+1)/float64(segs)
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)

		rad0 := mdlvnAdd3(mdlvnScale3(u, ca0), mdlvnScale3(v, sa0))
		rad1 := mdlvnAdd3(mdlvnScale3(u, ca1), mdlvnScale3(v, sa1))

		q0 := mdlvnAdd3(p0, mdlvnScale3(rad0, r0))
		q1 := mdlvnAdd3(p0, mdlvnScale3(rad1, r0))
		q2 := mdlvnAdd3(p1, mdlvnScale3(rad1, r1))
		q3 := mdlvnAdd3(p1, mdlvnScale3(rad0, r1))

		n0 := mdlvnNormalize3(mdlvnAdd3(rad0, mdlvnScale3(d, slope)))
		n1 := mdlvnNormalize3(mdlvnAdd3(rad1, mdlvnScale3(d, slope)))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		v0 := sub.addVertex(q0, n0, u0, 0)
		v1 := sub.addVertex(q1, n1, u1, 0)
		v2 := sub.addVertex(q2, n1, u1, length)
		v3 := sub.addVertex(q3, n0, u0, length)

		if mdlvnDot3(mdlvnCross3(mdlvnSub3(q1, q0), mdlvnSub3(q2, q0)), n0) >= 0 {
			sub.addTri(v0, v1, v2)
			sub.addTri(v0, v2, v3)
		} else {
			sub.addTri(v0, v2, v1)
			sub.addTri(v0, v3, v2)
		}
	}

	// Bottom cap at p0 (-d).
	if r0 > 1e-6 {
		nBot := mdlvnScale3(d, -1)
		cIdx := sub.addVertex(p0, nBot, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := phase + 2*math.Pi*float64(i)/float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			pt := mdlvnAdd3(p0, mdlvnScale3(mdlvnAdd3(mdlvnScale3(u, ca), mdlvnScale3(v, sa)), r0))
			ring[i] = sub.addVertex(pt, nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			sub.addTri(cIdx, ring[j], ring[i])
		}
	}
	// Top cap at p1 (+d).
	if r1 > 1e-6 {
		cIdx := sub.addVertex(p1, d, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := phase + 2*math.Pi*float64(i)/float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			pt := mdlvnAdd3(p1, mdlvnScale3(mdlvnAdd3(mdlvnScale3(u, ca), mdlvnScale3(v, sa)), r1))
			ring[i] = sub.addVertex(pt, d, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			sub.addTri(cIdx, ring[i], ring[j])
		}
	}
}

// mdlvnWheelSpec configures a single vehicle wheel.
type mdlvnWheelSpec struct {
	cx, cy, cz float64
	radius     float64
	width      float64
	allTerrain bool
	dually     bool
	phase      float64
}

func mdlvnAddWheel(mats *mdlvnMaterials, w mdlvnWheelSpec) {
	// Outer tire barrel + chamfered shoulders.
	addSingleTire := func(cx, width float64, showHub bool) {
		hw := width * 0.5
		shW := width * 0.14
		midR := w.radius
		sideR := w.radius * 0.90
		rimR := w.radius * 0.56

		// Center tread cylinder.
		mdlvnAddCylinder(mats.trim,
			mdlvnVec3{cx - (hw - shW), w.cy, w.cz},
			mdlvnVec3{cx + (hw - shW), w.cy, w.cz},
			midR, midR, mdlvnWheelSegs, w.phase)
		// Chamfered shoulders.
		mdlvnAddCylinder(mats.trim,
			mdlvnVec3{cx - hw, w.cy, w.cz},
			mdlvnVec3{cx - (hw - shW), w.cy, w.cz},
			sideR, midR, mdlvnWheelSegs, w.phase)
		mdlvnAddCylinder(mats.trim,
			mdlvnVec3{cx + (hw - shW), w.cy, w.cz},
			mdlvnVec3{cx + hw, w.cy, w.cz},
			midR, sideR, mdlvnWheelSegs, w.phase)

		// Tire tread blocks around circumference (chunkier for all-terrain camper).
		lugCount := 16
		lugH := 0.012
		lugLen := 0.055
		lugW := width * 0.78
		if w.allTerrain {
			lugCount = 18
			lugH = 0.022
			lugLen = 0.068
			lugW = width * 0.88
		}
		for i := 0; i < lugCount; i++ {
			ang := w.phase + 2*math.Pi*float64(i)/float64(lugCount)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mdlvnVec3{0, sa, ca}
			tanDir := mdlvnVec3{0, -ca, sa}
			// Keep tread lugs flush with outer radius so minY stays predictable.
			c := mdlvnVec3{
				x: cx,
				y: w.cy + sa*(midR-lugH*0.35),
				z: w.cz + ca*(midR-lugH*0.35),
			}
			mdlvnAddOrientedBox(mats.trim, c, mdlvnVec3{1, 0, 0}, radDir, tanDir, lugW, lugH, lugLen)
		}

		// Metallic rim barrel & hubcap.
		if showHub {
			outSign := 1.0
			if cx < 0 {
				outSign = -1.0
			}
			mdlvnAddCylinder(mats.metal,
				mdlvnVec3{cx - hw*0.72, w.cy, w.cz},
				mdlvnVec3{cx + hw*0.72, w.cy, w.cz},
				rimR, rimR, mdlvnWheelSegs, w.phase)
			// Outer dish lip and center hubcap.
			rimOutX := cx + outSign*(hw*0.78)
			hubOutX := cx + outSign*(hw*0.92)
			mdlvnAddCylinder(mats.metal,
				mdlvnVec3{cx + outSign*(hw*0.50), w.cy, w.cz},
				mdlvnVec3{rimOutX, w.cy, w.cz},
				rimR*0.96, rimR*0.82, mdlvnWheelSegs, w.phase)
			mdlvnAddCylinder(mats.metal,
				mdlvnVec3{rimOutX - outSign*0.02, w.cy, w.cz},
				mdlvnVec3{hubOutX, w.cy, w.cz},
				rimR*0.36, rimR*0.26, 12, w.phase)

			// 6 lug bolts around hubcap.
			lugRingR := rimR * 0.56
			for i := 0; i < 6; i++ {
				ang := w.phase + 2*math.Pi*float64(i)/6.0
				ly := w.cy + math.Sin(ang)*lugRingR
				lz := w.cz + math.Cos(ang)*lugRingR
				mdlvnAddCylinder(mats.trim,
					mdlvnVec3{rimOutX - outSign*0.01, ly, lz},
					mdlvnVec3{rimOutX + outSign*0.025, ly, lz},
					0.016, 0.014, 6, 0)
			}
		}
	}

	if w.dually {
		sign := 1.0
		if w.cx < 0 {
			sign = -1.0
		}
		singleW := w.width * 0.68
		gap := singleW*0.5 + 0.025
		addSingleTire(w.cx-sign*gap, singleW, false)
		addSingleTire(w.cx+sign*gap*0.65, singleW, true)
	} else {
		addSingleTire(w.cx, w.width, true)
	}
}

// mdlvnAddChassis builds the ladder frame, axles, differential, fuel tank, and exhaust.
func mdlvnAddChassis(mats *mdlvnMaterials, frameW, zRear, zFront, floorY, wheelR, axleY float64) {
	railX := frameW * 0.34
	frameLen := zFront - zRear
	frameMidZ := (zRear + zFront) * 0.5
	railY := floorY - 0.09

	// Longitudinal ladder-frame rails.
	mdlvnAddBox(mats.trim, -railX, railY, frameMidZ, 0.09, 0.14, frameLen)
	mdlvnAddBox(mats.trim, railX, railY, frameMidZ, 0.09, 0.14, frameLen)

	// Transverse crossmembers.
	for i := 0; i <= 5; i++ {
		z := zRear + 0.25 + (frameLen-0.50)*float64(i)/5.0
		mdlvnAddBox(mats.trim, 0, railY, z, railX*2.0, 0.09, 0.08)
	}

	// Front and rear axle tubes.
	axleSpan := frameW * 0.92
	mdlvnAddCylinder(mats.trim, mdlvnVec3{-axleSpan * 0.5, axleY, zFront - 0.58}, mdlvnVec3{axleSpan * 0.5, axleY, zFront - 0.58}, 0.048, 0.048, 10, 0)
	mdlvnAddCylinder(mats.trim, mdlvnVec3{-axleSpan * 0.5, axleY, zRear + 0.92}, mdlvnVec3{axleSpan * 0.5, axleY, zRear + 0.92}, 0.056, 0.056, 10, 0)
	// Rear differential housing.
	mdlvnAddBox(mats.trim, 0, axleY, zRear+0.92, 0.24, 0.22, 0.24)
	// Driveshaft.
	mdlvnAddCylinder(mats.metal, mdlvnVec3{0, axleY + 0.04, zRear + 0.98}, mdlvnVec3{0, railY - 0.02, zFront - 1.15}, 0.036, 0.036, 8, 0)

	// Under-floor fuel tank on left side.
	mdlvnAddBox(mats.trim, -railX-0.16, railY-0.02, frameMidZ+0.10, 0.28, 0.22, 1.05)

	// Exhaust muffler and tailpipe exiting rear-left.
	mdlvnAddCylinder(mats.metal, mdlvnVec3{railX * 0.55, railY - 0.07, zRear + 1.50}, mdlvnVec3{railX * 0.55, railY - 0.07, zRear + 2.35}, 0.075, 0.075, 10, 0)
	mdlvnAddCylinder(mats.metal, mdlvnVec3{railX * 0.55, railY - 0.07, zRear + 0.15}, mdlvnVec3{railX * 0.55, railY - 0.07, zRear + 1.50}, 0.032, 0.032, 8, 0)
	_ = wheelR
}

// mdlvnCabSpec holds shared front cab dimensions so all 3 styles share a coherent front end.
type mdlvnCabSpec struct {
	width       float64
	floorY      float64
	beltY       float64
	roofY       float64
	zCabBack    float64
	zWindBottom float64
	zHoodFront  float64
	bullBar     bool
	lightBar    bool
	lit         bool
}

func mdlvnAddFrontCab(mats *mdlvnMaterials, c mdlvnCabSpec) {
	hw := c.width * 0.5
	hoodTopY := c.beltY - 0.05
	noseTopY := c.floorY + 0.56
	zWindTop := c.zWindBottom - 0.54

	// Main cab lower body (hood + front fenders + cab side base).
	cabProfile := [][2]float64{
		{c.zCabBack, c.floorY},
		{c.zHoodFront - 0.06, c.floorY},
		{c.zHoodFront, c.floorY + 0.12},
		{c.zHoodFront, noseTopY},
		{c.zHoodFront - 0.12, noseTopY + 0.16},
		{c.zWindBottom, hoodTopY},
		{c.zCabBack, hoodTopY},
	}
	mdlvnAddExtrudedProfileX(mats.body, -hw, hw, cabProfile)

	// Cab roof cap and pillars (left/right A-pillars + B-pillars + roof header).
	roofH := c.roofY - hoodTopY
	// Roof panel.
	roofProfile := [][2]float64{
		{c.zCabBack, c.roofY - 0.12},
		{zWindTop + 0.06, c.roofY - 0.12},
		{zWindTop, c.roofY - 0.04},
		{zWindTop - 0.08, c.roofY},
		{c.zCabBack, c.roofY},
	}
	mdlvnAddExtrudedProfileX(mats.body, -hw*0.92, hw*0.92, roofProfile)

	// A-pillars (sloped along windshield).
	aDir := mdlvnNormalize3(mdlvnVec3{0, (c.roofY - 0.08) - hoodTopY, zWindTop - c.zWindBottom})
	aLen := mdlvnLen3(mdlvnVec3{0, (c.roofY - 0.08) - hoodTopY, zWindTop - c.zWindBottom})
	aMidY := (hoodTopY + (c.roofY - 0.08)) * 0.5
	aMidZ := (c.zWindBottom + zWindTop) * 0.5
	aNorm := mdlvnNormalize3(mdlvnCross3(mdlvnVec3{1, 0, 0}, aDir))
	for _, side := range []float64{-1, 1} {
		mdlvnAddOrientedBox(mats.body,
			mdlvnVec3{side * (hw - 0.065), aMidY, aMidZ},
			mdlvnVec3{1, 0, 0}, aDir, aNorm,
			0.11, aLen+0.04, 0.11)
		// B-pillars at rear of cab doors.
		mdlvnAddBox(mats.body, side*(hw-0.06), hoodTopY+roofH*0.5, c.zCabBack+0.08, 0.11, roofH, 0.16)
		// Upper door frames.
		mdlvnAddBox(mats.body, side*(hw-0.055), c.roofY-0.06, (c.zCabBack+zWindTop)*0.5, 0.10, 0.12, (zWindTop-c.zCabBack)+0.06)
	}

	// Sloped tinted windshield glass + black gasket border.
	mdlvnAddOrientedBox(mats.glass,
		mdlvnVec3{0, aMidY, aMidZ - 0.015},
		mdlvnVec3{1, 0, 0}, aDir, aNorm,
		c.width-0.22, aLen-0.06, 0.03)
	// Windshield wipers.
	for _, wx := range []float64{-0.36, 0.24} {
		mdlvnAddOrientedBox(mats.trim,
			mdlvnVec3{wx, hoodTopY + 0.16, c.zWindBottom - 0.09},
			mdlvnVec3{0.88, 0.42, -0.22}, mdlvnVec3{-0.42, 0.88, 0.0}, mdlvnVec3{0, 0, 1},
			0.48, 0.022, 0.025)
	}

	// Cab side windows (left and right).
	winZ0 := c.zCabBack + 0.18
	winZ1 := c.zWindBottom - 0.16
	winMidZ := (winZ0 + winZ1) * 0.5
	winLen := winZ1 - winZ0
	winMidY := hoodTopY + roofH*0.46
	winH := roofH * 0.74
	for _, side := range []float64{-1, 1} {
		mdlvnAddBox(mats.glass, side*(hw-0.03), winMidY, winMidZ, 0.04, winH, winLen)
		// Lower door rub molding.
		mdlvnAddBox(mats.trim, side*(hw+0.015), c.floorY+0.22, (c.zCabBack+c.zWindBottom)*0.5, 0.035, 0.18, (c.zWindBottom-c.zCabBack)-0.08)
		// Exterior cab door handle.
		mdlvnAddBox(mats.trim, side*(hw+0.025), hoodTopY-0.14, c.zCabBack+0.26, 0.04, 0.055, 0.17)

		// Twin-arm commercial side mirror on stalk.
		mZ := c.zWindBottom - 0.18
		mY := hoodTopY + 0.18
		mdlvnAddBox(mats.trim, side*(hw+0.11), mY+0.08, mZ, 0.22, 0.028, 0.028)
		mdlvnAddBox(mats.trim, side*(hw+0.11), mY-0.08, mZ, 0.22, 0.028, 0.028)
		mdlvnAddBox(mats.trim, side*(hw+0.22), mY, mZ, 0.07, 0.30, 0.13)
		mdlvnAddBox(mats.glass, side*(hw+0.22), mY, mZ-0.068, 0.055, 0.25, 0.012)
	}

	// Cab interior silhouette (dashboard, steering wheel, two seats) visible through glass.
	mdlvnAddBox(mats.trim, 0, hoodTopY-0.08, c.zWindBottom-0.20, c.width-0.28, 0.32, 0.38)
	mdlvnAddCylinder(mats.trim,
		mdlvnVec3{-hw * 0.44, hoodTopY - 0.06, c.zWindBottom - 0.42},
		mdlvnVec3{-hw * 0.44, hoodTopY + 0.04, c.zWindBottom - 0.56},
		0.17, 0.17, 12, 0)
	for _, sx := range []float64{-hw * 0.44, hw * 0.44} {
		// Seat cushion and backrest.
		mdlvnAddBox(mats.trim, sx, c.floorY+0.44, c.zCabBack+0.46, 0.46, 0.14, 0.48)
		mdlvnAddBox(mats.trim, sx, c.floorY+0.88, c.zCabBack+0.26, 0.44, 0.72, 0.14)
	}

	// Molded front bumper with center air dam and step recess.
	bumpY := c.floorY + 0.16
	mdlvnAddBox(mats.trim, 0, bumpY, c.zHoodFront+0.07, c.width+0.05, 0.34, 0.18)
	mdlvnAddBox(mats.trim, 0, bumpY-0.06, c.zHoodFront+0.15, c.width*0.42, 0.10, 0.05)
	// Front license plate.
	mdlvnAddBox(mats.metal, 0, bumpY+0.02, c.zHoodFront+0.165, 0.38, 0.14, 0.015)

	// Front radiator grille with horizontal slats & emblem.
	grilleY := noseTopY - 0.06
	mdlvnAddBox(mats.trim, 0, grilleY, c.zHoodFront+0.01, c.width*0.54, 0.30, 0.05)
	for i := 0; i < 4; i++ {
		sy := grilleY - 0.10 + float64(i)*0.066
		mdlvnAddBox(mats.metal, 0, sy, c.zHoodFront+0.036, c.width*0.50, 0.018, 0.02)
	}
	// Emblem ring in center of grille.
	mdlvnAddCylinder(mats.metal,
		mdlvnVec3{0, grilleY, c.zHoodFront + 0.02},
		mdlvnVec3{0, grilleY, c.zHoodFront + 0.055},
		0.065, 0.065, 12, 0)

	// Headlights & amber turn signals (left & right).
	hlX := c.width * 0.38
	for _, side := range []float64{-1, 1} {
		// Headlight bezel & LED emitter.
		mdlvnAddBox(mats.trim, side*hlX, grilleY+0.02, c.zHoodFront+0.01, 0.32, 0.20, 0.06)
		mdlvnAddBox(mats.headlight, side*hlX, grilleY+0.02, c.zHoodFront+0.042, 0.26, 0.14, 0.025)
		// Corner amber turn signal.
		mdlvnAddBox(mats.marker, side*(hw-0.03), grilleY+0.02, c.zHoodFront-0.03, 0.05, 0.14, 0.11)
		// Lower fog lights in bumper.
		mdlvnAddBox(mats.headlight, side*(hw-0.22), bumpY-0.02, c.zHoodFront+0.165, 0.14, 0.08, 0.02)
	}

	// Optional overland bull bar / brush guard (camper).
	if c.bullBar {
		barZ := c.zHoodFront + 0.24
		mdlvnAddCylinder(mats.trim, mdlvnVec3{-0.55, bumpY - 0.02, barZ}, mdlvnVec3{0.55, bumpY - 0.02, barZ}, 0.034, 0.034, 10, 0)
		mdlvnAddCylinder(mats.trim, mdlvnVec3{-0.46, grilleY + 0.14, barZ - 0.02}, mdlvnVec3{0.46, grilleY + 0.14, barZ - 0.02}, 0.030, 0.030, 10, 0)
		for _, sx := range []float64{-0.46, 0.46} {
			mdlvnAddCylinder(mats.trim, mdlvnVec3{sx, bumpY - 0.02, barZ}, mdlvnVec3{sx, grilleY + 0.14, barZ - 0.02}, 0.030, 0.030, 10, 0)
			mdlvnAddBox(mats.trim, sx, bumpY-0.02, c.zHoodFront+0.15, 0.05, 0.08, 0.18)
		}
		// Twin auxiliary off-road flood lamps on bull bar.
		for _, sx := range []float64{-0.22, 0.22} {
			mdlvnAddCylinder(mats.trim, mdlvnVec3{sx, grilleY + 0.18, barZ - 0.04}, mdlvnVec3{sx, grilleY + 0.18, barZ + 0.03}, 0.075, 0.075, 12, 0)
			mdlvnAddCylinder(mats.headlight, mdlvnVec3{sx, grilleY + 0.18, barZ + 0.025}, mdlvnVec3{sx, grilleY + 0.18, barZ + 0.042}, 0.062, 0.062, 12, 0)
		}
	}

	// Optional roof brow LED light bar (camper).
	if c.lightBar {
		lbY := c.roofY + 0.065
		lbZ := zWindTop - 0.02
		mdlvnAddBox(mats.trim, 0, lbY, lbZ, c.width*0.64, 0.08, 0.09)
		mdlvnAddBox(mats.headlight, 0, lbY, lbZ+0.046, c.width*0.60, 0.052, 0.016)
	}
}

// mdlvnAddWheelArchFlares appends molded matte-black wheel arch flares at a given axle Z.
func mdlvnAddWheelArchFlares(mats *mdlvnMaterials, bodyHalfW, axleZ, wheelY, archR, thick float64) {
	segs := 10
	for _, side := range []float64{-1, 1} {
		xCenter := side * (bodyHalfW + thick*0.35)
		for i := 0; i < segs; i++ {
			a0 := math.Pi * float64(i) / float64(segs)
			a1 := math.Pi * float64(i+1) / float64(segs)
			am := (a0 + a1) * 0.5
			p0 := mdlvnVec3{xCenter, wheelY + math.Sin(a0)*archR, axleZ + math.Cos(a0)*archR}
			p1 := mdlvnVec3{xCenter, wheelY + math.Sin(a1)*archR, axleZ + math.Cos(a1)*archR}
			segDir := mdlvnNormalize3(mdlvnSub3(p1, p0))
			segLen := mdlvnLen3(mdlvnSub3(p1, p0))
			radDir := mdlvnVec3{0, math.Sin(am), math.Cos(am)}
			mid := mdlvnScale3(mdlvnAdd3(p0, p1), 0.5)
			mdlvnAddOrientedBox(mats.trim, mid, mdlvnVec3{1, 0, 0}, radDir, segDir, thick, 0.075, segLen+0.025)
		}
	}
}

// mdlvnAddCargoParcels populates interior metal shelving and deterministic corrugated cardboard shipping boxes.
func mdlvnAddCargoParcels(mats *mdlvnMaterials, rng *mdlvnRNG, xMin, xMax, floorY, zRear, zFront float64) {
	// Left-wall metal parcel shelving rack (driver side).
	shelfX := xMin + 0.24
	shelfLen := (zFront - zRear) - 0.35
	shelfMidZ := (zRear + zFront) * 0.5
	for _, sy := range []float64{floorY + 0.58, floorY + 1.18} {
		mdlvnAddBox(mats.metal, shelfX, sy, shelfMidZ, 0.44, 0.032, shelfLen)
	}
	// Vertical shelf posts.
	for i := 0; i < 4; i++ {
		pz := zRear + 0.25 + shelfLen*float64(i)/3.0
		mdlvnAddBox(mats.metal, xMin+0.05, floorY+0.80, pz, 0.035, 1.56, 0.035)
		mdlvnAddBox(mats.metal, xMin+0.44, floorY+0.80, pz, 0.035, 1.56, 0.035)
	}

	// Parcels on shelves.
	for _, baseY := range []float64{floorY + 0.60, floorY + 1.20} {
		curZ := zRear + 0.32
		for curZ < zFront-0.45 {
			bw := rng.rangeF(0.28, 0.38)
			bh := rng.rangeF(0.22, 0.38)
			bd := rng.rangeF(0.30, 0.48)
			if curZ+bd > zFront-0.25 {
				break
			}
			yaw := rng.rangeF(-0.08, 0.08)
			mdlvnAddRotYBox(mats.cargo, shelfX+rng.rangeF(-0.02, 0.02), baseY+bh*0.5, curZ+bd*0.5, bw, bh, bd, yaw)
			// Packing tape strip along top.
			mdlvnAddRotYBox(mats.accent, shelfX, baseY+bh+0.004, curZ+bd*0.5, bw*0.18, 0.008, bd*0.92, yaw)
			curZ += bd + rng.rangeF(0.06, 0.16)
		}
	}

	// Stacked floor shipping parcels near rear & mid cargo bay (clearly visible when doors open).
	floorStackZ := []float64{zRear + 0.42, zRear + 1.05, zRear + 1.72, zRear + 2.35}
	for _, sz := range floorStackZ {
		if sz > zFront-0.45 {
			continue
		}
		bx := rng.rangeF(-0.12, xMax-0.44)
		bw := rng.rangeF(0.42, 0.56)
		bh := rng.rangeF(0.32, 0.44)
		bd := rng.rangeF(0.42, 0.56)
		yaw := rng.rangeF(-0.14, 0.14)
		mdlvnAddRotYBox(mats.cargo, bx, floorY+bh*0.5, sz, bw, bh, bd, yaw)
		mdlvnAddRotYBox(mats.accent, bx, floorY+bh+0.004, sz, bw*0.14, 0.008, bd*0.94, yaw)

		// Second stacked box on top.
		bw2 := bw * rng.rangeF(0.68, 0.88)
		bh2 := rng.rangeF(0.24, 0.36)
		bd2 := bd * rng.rangeF(0.68, 0.88)
		yaw2 := yaw + rng.rangeF(-0.18, 0.18)
		mdlvnAddRotYBox(mats.cargo, bx+rng.rangeF(-0.04, 0.04), floorY+bh+bh2*0.5, sz+rng.rangeF(-0.04, 0.04), bw2, bh2, bd2, yaw2)
	}
}

// mdlvnBuildCourier builds the high-roof Sprinter-style commercial parcel delivery van.
func mdlvnBuildCourier(mats *mdlvnMaterials, rng *mdlvnRNG, opts mdlvnOptions) {
	bodyW := 2.08
	hw := bodyW * 0.5
	wheelR := 0.37
	wheelW := 0.25
	axleY := wheelR
	floorY := 0.54
	beltY := 1.48
	roofY := 2.66

	zRear := -2.92
	zCabBack := 1.15
	zWindBottom := 2.24
	zHoodFront := 2.94
	zRearAxle := -1.86
	zFrontAxle := 2.02

	// Chassis & 4 wheels.
	mdlvnAddChassis(mats, bodyW, zRear+0.12, zHoodFront-0.25, floorY, wheelR, axleY)
	for _, zAx := range []float64{zRearAxle, zFrontAxle} {
		for _, side := range []float64{-1, 1} {
			mdlvnAddWheel(mats, mdlvnWheelSpec{
				cx:     side * (hw - wheelW*0.46),
				cy:     axleY,
				cz:     zAx,
				radius: wheelR,
				width:  wheelW,
				phase:  rng.rangeF(0, 2*math.Pi),
			})
		}
	}
	mdlvnAddWheelArchFlares(mats, hw, zFrontAxle, axleY, wheelR+0.09, 0.06)
	mdlvnAddWheelArchFlares(mats, hw, zRearAxle, axleY, wheelR+0.09, 0.06)

	// Front cab (high-roof transition).
	mdlvnAddFrontCab(mats, mdlvnCabSpec{
		width:       bodyW,
		floorY:      floorY,
		beltY:       beltY,
		roofY:       roofY - 0.16,
		zCabBack:    zCabBack,
		zWindBottom: zWindBottom,
		zHoodFront:  zHoodFront,
		lit:         opts.lit,
	})

	// High-roof aerodynamic brow over cab.
	browProfile := [][2]float64{
		{zCabBack, roofY - 0.24},
		{zWindBottom - 0.58, roofY - 0.24},
		{zWindBottom - 0.50, roofY - 0.14},
		{zCabBack + 0.18, roofY},
		{zCabBack, roofY},
	}
	mdlvnAddExtrudedProfileX(mats.body, -hw*0.90, hw*0.90, browProfile)

	// Cargo bay shell: floor, roof, left wall, right wall with sliding doorway cutout, bulkhead.
	cargoLen := zCabBack - zRear
	cargoMidZ := (zRear + zCabBack) * 0.5
	wallT := 0.075
	bodyH := roofY - floorY

	// Cargo floor + rear wheelhouse boxes.
	mdlvnAddBox(mats.trim, 0, floorY+0.04, cargoMidZ, bodyW-0.06, 0.08, cargoLen)
	for _, side := range []float64{-1, 1} {
		mdlvnAddBox(mats.trim, side*(hw-0.22), floorY+0.24, zRearAxle, 0.34, 0.36, 0.88)
	}
	// Bulkhead wall behind cab seats.
	mdlvnAddBox(mats.trim, 0, floorY+bodyH*0.5, zCabBack-0.02, bodyW-0.12, bodyH-0.12, 0.05)

	// Left cargo wall (solid) + chamfered roof shoulder.
	mdlvnAddBox(mats.body, -hw+wallT*0.5, floorY+bodyH*0.5-0.06, cargoMidZ, wallT, bodyH-0.12, cargoLen)
	// Right cargo wall with curbside sliding doorway opening [zDoorRear..zDoorFront].
	zDoorFront := zCabBack - 0.06
	zDoorRear := zDoorFront - 1.24
	rearRightLen := zDoorRear - zRear
	mdlvnAddBox(mats.body, hw-wallT*0.5, floorY+bodyH*0.5-0.06, (zRear+zDoorRear)*0.5, wallT, bodyH-0.12, rearRightLen)
	// Header and sill framing around curbside doorway.
	doorTopY := roofY - 0.24
	mdlvnAddBox(mats.body, hw-wallT*0.5, (doorTopY+roofY-0.12)*0.5, (zDoorRear+zDoorFront)*0.5, wallT, (roofY-0.12)-doorTopY, zDoorFront-zDoorRear)
	mdlvnAddBox(mats.body, hw-wallT*0.5, floorY+0.05, (zDoorRear+zDoorFront)*0.5, wallT, 0.10, zDoorFront-zDoorRear)

	// High-roof top cap with gentle chamfered shoulders.
	mdlvnAddBox(mats.body, 0, roofY-0.04, cargoMidZ, bodyW-0.22, 0.08, cargoLen)
	for _, side := range []float64{-1, 1} {
		mdlvnAddOrientedBox(mats.body,
			mdlvnVec3{side * (hw - 0.06), roofY - 0.08, cargoMidZ},
			mdlvnNormalize3(mdlvnVec3{side * 0.7, 0.7, 0}),
			mdlvnNormalize3(mdlvnVec3{-side * 0.7, 0.7, 0}),
			mdlvnVec3{0, 0, 1},
			0.07, 0.16, cargoLen)
	}

	// Lower matte-black side cladding and fleet accent stripe along flanks.
	mdlvnAddBox(mats.trim, -hw-0.015, floorY+0.22, cargoMidZ, 0.035, 0.24, cargoLen-0.08)
	mdlvnAddBox(mats.trim, hw+0.015, floorY+0.22, (zRear+zDoorRear)*0.5, 0.035, 0.24, rearRightLen-0.06)
	mdlvnAddBox(mats.accent, -hw-0.01, beltY-0.12, cargoMidZ, 0.02, 0.16, cargoLen-0.12)
	mdlvnAddBox(mats.accent, hw+0.01, beltY-0.12, (zRear+zDoorRear)*0.5, 0.02, 0.16, rearRightLen-0.10)

	// Exterior sliding door track rail on curbside rear panel.
	mdlvnAddBox(mats.trim, hw+0.02, beltY-0.02, (zRear+zDoorRear)*0.5+0.04, 0.04, 0.055, rearRightLen-0.18)

	// Curbside sliding door panel (closed flush or slid back along track when -open).
	doorW := zDoorFront - zDoorRear
	doorH := doorTopY - (floorY + 0.10)
	doorMidY := (floorY + 0.10 + doorTopY) * 0.5
	slideZ := (zDoorRear + zDoorFront) * 0.5
	slideX := hw - wallT*0.45
	if opts.open {
		slideZ -= doorW * 0.84
		slideX = hw + 0.055
	}
	mdlvnAddBox(mats.body, slideX, doorMidY, slideZ, 0.06, doorH, doorW-0.02)
	mdlvnAddBox(mats.trim, slideX+0.035, floorY+0.22, slideZ, 0.025, 0.22, doorW-0.06)
	mdlvnAddBox(mats.accent, slideX+0.032, beltY-0.12, slideZ, 0.018, 0.16, doorW-0.06)
	mdlvnAddBox(mats.trim, slideX+0.045, beltY-0.18, slideZ+doorW*0.36, 0.04, 0.06, 0.16)

	// Twin rear swing barn doors (left & right), hinged at outer corners (-hw, zRear) and (+hw, zRear).
	barnH := (roofY - 0.18) - (floorY + 0.10)
	barnMidY := (floorY + 0.10 + roofY - 0.18) * 0.5
	barnW := hw - 0.08
	// Rear top header bar.
	mdlvnAddBox(mats.body, 0, roofY-0.10, zRear+0.04, bodyW-0.12, 0.16, 0.08)

	addBarnDoor := func(side float64, swingDeg float64) {
		hingeX := side * (hw - 0.06)
		hingeZ := zRear + 0.02
		yaw := -side * swingDeg * math.Pi / 180.0
		// Local offset from hinge toward center is -side * barnW * 0.5 along X.
		localOff := mdlvnVec3{-side * barnW * 0.5, 0, 0}
		rotOff := mdlvnRotY(localOff, yaw)
		cx := hingeX + rotOff.x
		cz := hingeZ + rotOff.z

		ax := mdlvnRotY(mdlvnVec3{1, 0, 0}, yaw)
		ay := mdlvnVec3{0, 1, 0}
		az := mdlvnRotY(mdlvnVec3{0, 0, 1}, yaw)

		// Main door slab.
		mdlvnAddOrientedBox(mats.body, mdlvnVec3{cx, barnMidY, cz}, ax, ay, az, barnW-0.015, barnH, 0.065)
		// Rear door tinted upper window.
		winOff := mdlvnAdd3(mdlvnVec3{cx, roofY - 0.62, cz}, mdlvnScale3(az, -0.025))
		mdlvnAddOrientedBox(mats.glass, winOff, ax, ay, az, barnW*0.72, 0.54, 0.03)
		// Fleet accent stripe on rear door.
		accOff := mdlvnAdd3(mdlvnVec3{cx, beltY - 0.12, cz}, mdlvnScale3(az, -0.036))
		mdlvnAddOrientedBox(mats.accent, accOff, ax, ay, az, barnW-0.04, 0.16, 0.016)
		// Rear door latch handle on right door.
		if side > 0 {
			hLocal := mdlvnAdd3(mdlvnVec3{cx, beltY - 0.22, cz}, mdlvnAdd3(mdlvnScale3(ax, -barnW*0.36), mdlvnScale3(az, -0.048)))
			mdlvnAddOrientedBox(mats.trim, hLocal, ax, ay, az, 0.055, 0.15, 0.04)
		}
		// Exterior heavy-duty barrel hinges at top and bottom.
		for _, hy := range []float64{floorY + 0.34, roofY - 0.42} {
			mdlvnAddBox(mats.metal, hingeX+side*0.02, hy, hingeZ-0.03, 0.06, 0.09, 0.07)
		}
	}

	leftSwing, rightSwing := 0.0, 0.0
	if opts.open {
		leftSwing = 114.0 + rng.rangeF(-4.0, 5.0)
		rightSwing = 122.0 + rng.rangeF(-4.0, 5.0)
	}
	addBarnDoor(-1, leftSwing)
	addBarnDoor(1, rightSwing)

	// Rear step bumper with brushed steel diamond-plate top + rubber corner endcaps.
	mdlvnAddBox(mats.trim, 0, floorY-0.04, zRear-0.11, bodyW+0.04, 0.18, 0.22)
	mdlvnAddBox(mats.metal, 0, floorY+0.055, zRear-0.12, bodyW-0.28, 0.025, 0.18)

	// Rear vertical stacked LED taillight clusters & 3rd high-mount brake light.
	for _, side := range []float64{-1, 1} {
		mdlvnAddBox(mats.trim, side*(hw-0.05), floorY+0.56, zRear-0.01, 0.12, 0.56, 0.05)
		mdlvnAddBox(mats.taillight, side*(hw-0.05), floorY+0.64, zRear-0.038, 0.085, 0.34, 0.025)
		mdlvnAddBox(mats.marker, side*(hw-0.05), floorY+0.39, zRear-0.038, 0.085, 0.11, 0.025)
	}
	// High-mount 3rd brake light above rear doors.
	mdlvnAddBox(mats.trim, 0, roofY-0.07, zRear-0.02, 0.36, 0.075, 0.045)
	mdlvnAddBox(mats.taillight, 0, roofY-0.07, zRear-0.046, 0.30, 0.045, 0.018)

	// Front roof brow amber clearance marker lights (5 lights).
	for _, mx := range []float64{-0.76, -0.32, 0.0, 0.32, 0.76} {
		mdlvnAddBox(mats.marker, mx, roofY-0.05, zCabBack+0.24, 0.08, 0.04, 0.04)
	}

	// Brushed steel roof ladder rack + clamped extension ladder on left side.
	rackY := roofY + 0.10
	rackZ0 := zRear + 0.30
	rackZ1 := zCabBack - 0.15
	rackLen := rackZ1 - rackZ0
	rackMidZ := (rackZ0 + rackZ1) * 0.5
	rackHalfW := hw - 0.18
	// Side rails.
	for _, side := range []float64{-1, 1} {
		mdlvnAddBox(mats.metal, side*rackHalfW, rackY, rackMidZ, 0.04, 0.05, rackLen)
	}
	// 4 transverse crossbars + mounting feet.
	for i := 0; i < 4; i++ {
		cz := rackZ0 + 0.12 + (rackLen-0.24)*float64(i)/3.0
		mdlvnAddBox(mats.metal, 0, rackY-0.02, cz, rackHalfW*2.04, 0.035, 0.045)
		for _, side := range []float64{-1, 1} {
			mdlvnAddBox(mats.trim, side*rackHalfW, roofY+0.03, cz, 0.05, 0.10, 0.08)
		}
	}
	// Stowed aluminum extension ladder on left side of roof rack.
	ladX := -rackHalfW * 0.44
	ladW := 0.42
	ladLen := rackLen - 0.20
	for _, side := range []float64{-1, 1} {
		mdlvnAddBox(mats.metal, ladX+side*ladW*0.5, rackY+0.055, rackMidZ, 0.032, 0.055, ladLen)
	}
	rungCount := 10
	for i := 0; i < rungCount; i++ {
		rz := (rackMidZ - ladLen*0.44) + (ladLen*0.88)*float64(i)/float64(rungCount-1)
		mdlvnAddCylinder(mats.metal,
			mdlvnVec3{ladX - ladW*0.5, rackY + 0.055, rz},
			mdlvnVec3{ladX + ladW*0.5, rackY + 0.055, rz},
			0.015, 0.015, 8, 0)
	}

	// Interior cargo bay shelving and stacked cardboard parcels.
	mdlvnAddCargoParcels(mats, rng, -hw+0.10, hw-0.12, floorY+0.08, zRear+0.18, zCabBack-0.12)
}

// mdlvnBuildBox builds the cutaway-cab commercial straight-box freight van with liftgate.
func mdlvnBuildBox(mats *mdlvnMaterials, rng *mdlvnRNG, opts mdlvnOptions) {
	cabW := 2.04
	boxW := 2.36
	hBoxW := boxW * 0.5
	wheelR := 0.40
	wheelW := 0.26
	axleY := wheelR
	floorY := 0.74
	cabFloorY := 0.58
	beltY := 1.52
	cabRoofY := 2.28
	boxRoofY := 3.12

	zRear := -3.22
	zBoxFront := 1.06
	zWindBottom := 2.18
	zHoodFront := 2.92
	zRearAxle := -1.86
	zFrontAxle := 2.00

	// Heavy chassis + front single wheels + rear dual wheels (dually).
	mdlvnAddChassis(mats, cabW, zRear+0.12, zHoodFront-0.25, cabFloorY, wheelR, axleY)
	for _, side := range []float64{-1, 1} {
		mdlvnAddWheel(mats, mdlvnWheelSpec{
			cx:     side * (cabW*0.5 - wheelW*0.44),
			cy:     axleY,
			cz:     zFrontAxle,
			radius: wheelR,
			width:  wheelW,
			phase:  rng.rangeF(0, 2*math.Pi),
		})
		mdlvnAddWheel(mats, mdlvnWheelSpec{
			cx:     side * (hBoxW - wheelW*0.72),
			cy:     axleY,
			cz:     zRearAxle,
			radius: wheelR,
			width:  wheelW,
			dually: true,
			phase:  rng.rangeF(0, 2*math.Pi),
		})
		// Rear rubber mudflaps behind dual wheels.
		mdlvnAddBox(mats.trim, side*(hBoxW-0.28), axleY-0.06, zRearAxle-wheelR-0.14, 0.46, 0.52, 0.025)
	}
	mdlvnAddWheelArchFlares(mats, cabW*0.5, zFrontAxle, axleY, wheelR+0.09, 0.06)

	// Cutaway front cab.
	mdlvnAddFrontCab(mats, mdlvnCabSpec{
		width:       cabW,
		floorY:      cabFloorY,
		beltY:       beltY,
		roofY:       cabRoofY,
		zCabBack:    zBoxFront,
		zWindBottom: zWindBottom,
		zHoodFront:  zHoodFront,
		lit:         opts.lit,
	})

	// Cab-over aerodynamic wind fairing bridging cab roof to tall cargo cube.
	fairingProfile := [][2]float64{
		{zBoxFront, cabRoofY - 0.02},
		{zWindBottom - 0.44, cabRoofY - 0.02},
		{zWindBottom - 0.52, cabRoofY + 0.16},
		{zBoxFront + 0.32, boxRoofY - 0.20},
		{zBoxFront, boxRoofY - 0.02},
	}
	mdlvnAddExtrudedProfileX(mats.body, -cabW*0.47, cabW*0.47, fairingProfile)

	// Tall corrugated aluminum cargo cube (hollow interior with rear opening).
	boxLen := zBoxFront - zRear
	boxMidZ := (zRear + zBoxFront) * 0.5
	boxH := boxRoofY - floorY
	wallT := 0.085

	// Floor, roof, front bulkhead, left & right walls.
	mdlvnAddBox(mats.trim, 0, floorY+0.05, boxMidZ, boxW-0.06, 0.10, boxLen)
	mdlvnAddBox(mats.body, 0, boxRoofY-0.04, boxMidZ, boxW, 0.08, boxLen)
	mdlvnAddBox(mats.body, 0, floorY+boxH*0.5, zBoxFront-wallT*0.5, boxW, boxH, wallT)
	for _, side := range []float64{-1, 1} {
		mdlvnAddBox(mats.body, side*(hBoxW-wallT*0.5), floorY+boxH*0.5, boxMidZ, wallT, boxH, boxLen)
		// Extruded aluminum top & bottom rub rails.
		mdlvnAddBox(mats.metal, side*(hBoxW+0.015), boxRoofY-0.06, boxMidZ, 0.04, 0.10, boxLen+0.02)
		mdlvnAddBox(mats.metal, side*(hBoxW+0.015), floorY+0.06, boxMidZ, 0.04, 0.12, boxLen+0.02)
		// Fleet accent livery band along sides.
		mdlvnAddBox(mats.accent, side*(hBoxW+0.01), floorY+boxH*0.42, boxMidZ, 0.02, 0.24, boxLen-0.16)
		// Vertical corrugated aluminum ribs along both flanks.
		ribCount := 13
		for i := 0; i < ribCount; i++ {
			rz := zRear + 0.22 + (boxLen-0.44)*float64(i)/float64(ribCount-1)
			mdlvnAddBox(mats.metal, side*(hBoxW+0.014), floorY+boxH*0.5, rz, 0.026, boxH-0.28, 0.036)
		}
		// Front & rear vertical corner extrusions.
		mdlvnAddBox(mats.metal, side*(hBoxW-0.02), floorY+boxH*0.5, zBoxFront+0.01, 0.09, boxH+0.02, 0.09)
		mdlvnAddBox(mats.metal, side*(hBoxW-0.02), floorY+boxH*0.5, zRear-0.01, 0.09, boxH+0.02, 0.09)
	}

	// Rear roll-up shutter door (closed slats or rolled up to top when -open).
	doorOpeningH := boxH - 0.22
	doorOpeningW := boxW - 0.24
	if !opts.open {
		slatCount := 10
		slatH := doorOpeningH / float64(slatCount)
		for i := 0; i < slatCount; i++ {
			sy := floorY + 0.12 + slatH*(float64(i)+0.5)
			mdlvnAddBox(mats.metal, 0, sy, zRear+0.04, doorOpeningW, slatH-0.012, 0.045)
		}
		// Rear roll-up handle bar & lock latch.
		mdlvnAddBox(mats.trim, 0, floorY+0.26, zRear-0.005, 0.34, 0.05, 0.05)
	} else {
		// Rolled shutter header at top of doorway.
		mdlvnAddBox(mats.metal, 0, boxRoofY-0.18, zRear+0.12, doorOpeningW, 0.22, 0.18)
	}

	// Rear hydraulic liftgate platform & twin vertical lift columns.
	for _, side := range []float64{-1, 1} {
		// Liftgate support column & hydraulic cylinder.
		mdlvnAddBox(mats.trim, side*(hBoxW-0.16), floorY-0.14, zRear-0.06, 0.10, 0.54, 0.10)
		mdlvnAddCylinder(mats.metal,
			mdlvnVec3{side * (hBoxW - 0.28), floorY - 0.34, zRear + 0.20},
			mdlvnVec3{side * (hBoxW - 0.28), floorY - 0.06, zRear - 0.10},
			0.032, 0.032, 8, 0)
	}
	gateW := boxW - 0.14
	gateDepth := 1.04
	if !opts.open {
		// Folded vertically flush against rear of box.
		mdlvnAddBox(mats.metal, 0, floorY+gateDepth*0.5-0.06, zRear-0.12, gateW, gateDepth, 0.065)
		mdlvnAddBox(mats.accent, 0, floorY+gateDepth-0.14, zRear-0.155, gateW-0.08, 0.09, 0.016)
	} else {
		// Deployed horizontally at loading height with staged freight parcels.
		gateY := floorY - 0.02
		gateMidZ := zRear - gateDepth*0.5 - 0.08
		mdlvnAddBox(mats.metal, 0, gateY, gateMidZ, gateW, 0.065, gateDepth)
		// Tapered loading ramp lip at rear edge of liftgate.
		mdlvnAddBox(mats.accent, 0, gateY-0.015, zRear-gateDepth-0.16, gateW, 0.032, 0.16)
		// Staged cardboard delivery boxes on the deployed liftgate.
		mdlvnAddRotYBox(mats.cargo, -0.36, gateY+0.25, gateMidZ, 0.54, 0.44, 0.50, rng.rangeF(-0.1, 0.1))
		mdlvnAddRotYBox(mats.cargo, 0.32, gateY+0.20, gateMidZ+0.05, 0.46, 0.34, 0.44, rng.rangeF(-0.1, 0.1))
	}

	// Rear bumper bar & recessed LED taillight cluster beneath cargo floor.
	mdlvnAddBox(mats.trim, 0, floorY-0.20, zRear-0.04, boxW-0.12, 0.18, 0.14)
	for _, side := range []float64{-1, 1} {
		mdlvnAddBox(mats.taillight, side*(hBoxW-0.34), floorY-0.20, zRear-0.115, 0.24, 0.09, 0.025)
		mdlvnAddBox(mats.marker, side*(hBoxW-0.14), floorY-0.20, zRear-0.115, 0.09, 0.09, 0.025)
	}

	// Top front amber clearance lights (5) & top rear red clearance lights (3).
	for _, mx := range []float64{-0.96, -0.32, 0.0, 0.32, 0.96} {
		mdlvnAddBox(mats.marker, mx, boxRoofY-0.06, zBoxFront+0.02, 0.085, 0.045, 0.04)
	}
	for _, rx := range []float64{-0.28, 0.0, 0.28} {
		mdlvnAddBox(mats.taillight, rx, boxRoofY-0.06, zRear-0.025, 0.08, 0.042, 0.035)
	}

	// Interior freight cargo stack.
	mdlvnAddCargoParcels(mats, rng, -hBoxW+0.14, hBoxW-0.14, floorY+0.10, zRear+0.20, zBoxFront-0.16)
}

// mdlvnBuildCamper builds the overland adventure camper conversion van.
func mdlvnBuildCamper(mats *mdlvnMaterials, rng *mdlvnRNG, opts mdlvnOptions) {
	bodyW := 2.10
	hw := bodyW * 0.5
	wheelR := 0.41
	wheelW := 0.29
	axleY := wheelR
	floorY := 0.62 // lifted overland suspension clearance
	beltY := 1.56
	roofY := 2.68

	zRear := -2.84
	zCabBack := 1.12
	zWindBottom := 2.20
	zHoodFront := 2.90
	zRearAxle := -1.80
	zFrontAxle := 1.98

	// Chassis & 4 chunky all-terrain tires.
	mdlvnAddChassis(mats, bodyW, zRear+0.12, zHoodFront-0.25, floorY, wheelR, axleY)
	for _, zAx := range []float64{zRearAxle, zFrontAxle} {
		for _, side := range []float64{-1, 1} {
			mdlvnAddWheel(mats, mdlvnWheelSpec{
				cx:         side * (hw - wheelW*0.38),
				cy:         axleY,
				cz:         zAx,
				radius:     wheelR,
				width:      wheelW,
				allTerrain: true,
				phase:      rng.rangeF(0, 2*math.Pi),
			})
		}
	}
	// Heavy flared off-road wheel arches.
	mdlvnAddWheelArchFlares(mats, hw, zFrontAxle, axleY, wheelR+0.11, 0.095)
	mdlvnAddWheelArchFlares(mats, hw, zRearAxle, axleY, wheelR+0.11, 0.095)

	// Front cab with off-road bull bar and roof LED light bar.
	mdlvnAddFrontCab(mats, mdlvnCabSpec{
		width:       bodyW,
		floorY:      floorY,
		beltY:       beltY,
		roofY:       roofY - 0.16,
		zCabBack:    zCabBack,
		zWindBottom: zWindBottom,
		zHoodFront:  zHoodFront,
		bullBar:     true,
		lightBar:    true,
		lit:         opts.lit,
	})

	// High-roof brow over cab.
	browProfile := [][2]float64{
		{zCabBack, roofY - 0.24},
		{zWindBottom - 0.58, roofY - 0.24},
		{zWindBottom - 0.50, roofY - 0.14},
		{zCabBack + 0.18, roofY},
		{zCabBack, roofY},
	}
	mdlvnAddExtrudedProfileX(mats.body, -hw*0.90, hw*0.90, browProfile)

	// Camper living/cargo shell.
	cargoLen := zCabBack - zRear
	cargoMidZ := (zRear + zCabBack) * 0.5
	wallT := 0.08
	bodyH := roofY - floorY

	mdlvnAddBox(mats.trim, 0, floorY+0.04, cargoMidZ, bodyW-0.06, 0.08, cargoLen)
	mdlvnAddBox(mats.body, -hw+wallT*0.5, floorY+bodyH*0.5-0.06, cargoMidZ, wallT, bodyH-0.12, cargoLen)

	// Curbside wall with sliding door cutout.
	zDoorFront := zCabBack - 0.06
	zDoorRear := zDoorFront - 1.20
	rearRightLen := zDoorRear - zRear
	doorTopY := roofY - 0.24
	mdlvnAddBox(mats.body, hw-wallT*0.5, floorY+bodyH*0.5-0.06, (zRear+zDoorRear)*0.5, wallT, bodyH-0.12, rearRightLen)
	mdlvnAddBox(mats.body, hw-wallT*0.5, (doorTopY+roofY-0.12)*0.5, (zDoorRear+zDoorFront)*0.5, wallT, (roofY-0.12)-doorTopY, zDoorFront-zDoorRear)
	mdlvnAddBox(mats.body, hw-wallT*0.5, floorY+0.05, (zDoorRear+zDoorFront)*0.5, wallT, 0.10, zDoorFront-zDoorRear)

	// High-roof cap + chamfered shoulders.
	mdlvnAddBox(mats.body, 0, roofY-0.04, cargoMidZ, bodyW-0.22, 0.08, cargoLen)
	for _, side := range []float64{-1, 1} {
		mdlvnAddOrientedBox(mats.body,
			mdlvnVec3{side * (hw - 0.06), roofY - 0.08, cargoMidZ},
			mdlvnNormalize3(mdlvnVec3{side * 0.7, 0.7, 0}),
			mdlvnNormalize3(mdlvnVec3{-side * 0.7, 0.7, 0}),
			mdlvnVec3{0, 0, 1},
			0.07, 0.16, cargoLen)
	}

	// Lower overland protective rock-slider cladding & accent band.
	mdlvnAddBox(mats.trim, -hw-0.02, floorY+0.20, cargoMidZ, 0.045, 0.26, cargoLen-0.08)
	mdlvnAddBox(mats.trim, hw+0.02, floorY+0.20, (zRear+zDoorRear)*0.5, 0.045, 0.26, rearRightLen-0.06)
	mdlvnAddBox(mats.accent, -hw-0.01, floorY+0.42, cargoMidZ, 0.02, 0.20, cargoLen-0.12)
	mdlvnAddBox(mats.accent, hw+0.01, floorY+0.42, (zRear+zDoorRear)*0.5, 0.02, 0.20, rearRightLen-0.10)

	// Side camper bunk window (left mid) + circular overland porthole windows (left & right rear quarters).
	mdlvnAddBox(mats.trim, -hw-0.018, beltY+0.34, zDoorFront-0.58, 0.04, 0.56, 1.06)
	mdlvnAddBox(mats.glass, -hw-0.032, beltY+0.34, zDoorFront-0.58, 0.025, 0.46, 0.96)
	portholeZ := zRear + 0.72
	portholeY := beltY + 0.36
	for _, side := range []float64{-1, 1} {
		mdlvnAddCylinder(mats.trim,
			mdlvnVec3{side * (hw - 0.02), portholeY, portholeZ},
			mdlvnVec3{side * (hw + 0.032), portholeY, portholeZ},
			0.26, 0.26, 16, 0)
		mdlvnAddCylinder(mats.glass,
			mdlvnVec3{side * (hw - 0.01), portholeY, portholeZ},
			mdlvnVec3{side * (hw + 0.040), portholeY, portholeZ},
			0.20, 0.20, 16, 0)
	}

	// Curbside sliding door with window.
	doorW := zDoorFront - zDoorRear
	doorH := doorTopY - (floorY + 0.10)
	doorMidY := (floorY + 0.10 + doorTopY) * 0.5
	slideZ := (zDoorRear + zDoorFront) * 0.5
	slideX := hw - wallT*0.45
	if opts.open {
		slideZ -= doorW * 0.82
		slideX = hw + 0.06
	}
	mdlvnAddBox(mats.body, slideX, doorMidY, slideZ, 0.065, doorH, doorW-0.02)
	mdlvnAddBox(mats.trim, slideX+0.038, beltY+0.34, slideZ, 0.03, 0.52, doorW*0.76)
	mdlvnAddBox(mats.glass, slideX+0.048, beltY+0.34, slideZ, 0.02, 0.44, doorW*0.68)
	mdlvnAddBox(mats.trim, slideX+0.04, floorY+0.20, slideZ, 0.03, 0.24, doorW-0.06)

	// Twin rear barn doors: left carries tubular climbing ladder, right carries full-size spare tire.
	barnH := (roofY - 0.18) - (floorY + 0.10)
	barnMidY := (floorY + 0.10 + roofY - 0.18) * 0.5
	barnW := hw - 0.08
	mdlvnAddBox(mats.body, 0, roofY-0.10, zRear+0.04, bodyW-0.12, 0.16, 0.08)

	addCamperBarnDoor := func(side float64, swingDeg float64) {
		hingeX := side * (hw - 0.06)
		hingeZ := zRear + 0.02
		yaw := -side * swingDeg * math.Pi / 180.0
		localOff := mdlvnVec3{-side * barnW * 0.5, 0, 0}
		rotOff := mdlvnRotY(localOff, yaw)
		cx := hingeX + rotOff.x
		cz := hingeZ + rotOff.z

		ax := mdlvnRotY(mdlvnVec3{1, 0, 0}, yaw)
		ay := mdlvnVec3{0, 1, 0}
		az := mdlvnRotY(mdlvnVec3{0, 0, 1}, yaw)

		mdlvnAddOrientedBox(mats.body, mdlvnVec3{cx, barnMidY, cz}, ax, ay, az, barnW-0.015, barnH, 0.065)

		if side < 0 {
			// Left door: tubular steel climbing ladder to roof rack.
			ladCenter := mdlvnAdd3(mdlvnVec3{cx, barnMidY + 0.08, cz}, mdlvnScale3(az, -0.11))
			for _, railOff := range []float64{-0.17, 0.17} {
				p0 := mdlvnAdd3(ladCenter, mdlvnAdd3(mdlvnScale3(ax, railOff), mdlvnVec3{0, -barnH * 0.44, 0}))
				p1 := mdlvnAdd3(ladCenter, mdlvnAdd3(mdlvnScale3(ax, railOff), mdlvnVec3{0, barnH * 0.50, 0}))
				mdlvnAddCylinder(mats.metal, p0, p1, 0.020, 0.020, 8, 0)
			}
			for i := 0; i < 6; i++ {
				ry := -barnH*0.38 + (barnH*0.80)*float64(i)/5.0
				p0 := mdlvnAdd3(ladCenter, mdlvnAdd3(mdlvnScale3(ax, -0.17), mdlvnVec3{0, ry, 0}))
				p1 := mdlvnAdd3(ladCenter, mdlvnAdd3(mdlvnScale3(ax, 0.17), mdlvnVec3{0, ry, 0}))
				mdlvnAddCylinder(mats.metal, p0, p1, 0.016, 0.016, 8, 0)
			}
		} else {
			// Right door: full-size spare all-terrain tire on carrier bracket.
			spCenter := mdlvnAdd3(mdlvnVec3{cx, beltY - 0.10, cz}, mdlvnScale3(az, -0.22))
			pFront := mdlvnAdd3(spCenter, mdlvnScale3(az, 0.13))
			pBack := mdlvnAdd3(spCenter, mdlvnScale3(az, -0.13))
			mdlvnAddCylinder(mats.trim, pFront, pBack, wheelR*0.92, wheelR*0.92, mdlvnWheelSegs, 0)
			mdlvnAddCylinder(mats.metal, mdlvnAdd3(spCenter, mdlvnScale3(az, 0.10)), mdlvnAdd3(spCenter, mdlvnScale3(az, -0.15)), wheelR*0.50, wheelR*0.46, mdlvnWheelSegs, 0)
			// Carrier mount bracket.
			mdlvnAddOrientedBox(mats.trim, mdlvnAdd3(spCenter, mdlvnScale3(az, 0.15)), ax, ay, az, 0.24, 0.24, 0.14)
		}
		for _, hy := range []float64{floorY + 0.34, roofY - 0.42} {
			mdlvnAddBox(mats.metal, hingeX+side*0.02, hy, hingeZ-0.03, 0.06, 0.09, 0.07)
		}
	}

	leftSwing, rightSwing := 0.0, 0.0
	if opts.open {
		leftSwing = 108.0 + rng.rangeF(-4.0, 4.0)
		rightSwing = 118.0 + rng.rangeF(-4.0, 4.0)
	}
	addCamperBarnDoor(-1, leftSwing)
	addCamperBarnDoor(1, rightSwing)

	// Rear off-road steel bumper + recovery shackles + vertical LED taillights.
	mdlvnAddBox(mats.trim, 0, floorY-0.03, zRear-0.12, bodyW+0.06, 0.20, 0.22)
	for _, side := range []float64{-1, 1} {
		mdlvnAddBox(mats.metal, side*0.56, floorY-0.04, zRear-0.25, 0.06, 0.10, 0.08)
		mdlvnAddBox(mats.trim, side*(hw-0.05), floorY+0.56, zRear-0.01, 0.12, 0.54, 0.05)
		mdlvnAddBox(mats.taillight, side*(hw-0.05), floorY+0.64, zRear-0.038, 0.085, 0.32, 0.025)
		mdlvnAddBox(mats.marker, side*(hw-0.05), floorY+0.39, zRear-0.038, 0.085, 0.11, 0.025)
	}

	// Expedition roof rack + dual photovoltaic solar panels + recovery gear case.
	rackY := roofY + 0.11
	rackZ0 := zRear + 0.16
	rackZ1 := zCabBack + 0.10
	rackLen := rackZ1 - rackZ0
	rackMidZ := (rackZ0 + rackZ1) * 0.5
	rackHalfW := hw - 0.16
	// Perimeter basket rails.
	for _, side := range []float64{-1, 1} {
		mdlvnAddBox(mats.trim, side*rackHalfW, rackY, rackMidZ, 0.045, 0.09, rackLen)
	}
	mdlvnAddBox(mats.trim, 0, rackY, rackZ0, rackHalfW*2.04, 0.09, 0.045)
	mdlvnAddBox(mats.trim, 0, rackY, rackZ1, rackHalfW*2.04, 0.09, 0.045)
	// Mounting brackets.
	for i := 0; i < 4; i++ {
		bz := rackZ0 + 0.20 + (rackLen-0.40)*float64(i)/3.0
		for _, side := range []float64{-1, 1} {
			mdlvnAddBox(mats.trim, side*rackHalfW, roofY+0.03, bz, 0.05, 0.10, 0.08)
		}
	}
	// Two solar panels inside the expedition rack.
	for _, sz := range []float64{rackMidZ - 0.92, rackMidZ + 0.18} {
		mdlvnAddBox(mats.metal, 0.08, rackY-0.01, sz, 1.24, 0.04, 0.92)
		mdlvnAddBox(mats.solar, 0.08, rackY+0.014, sz, 1.16, 0.018, 0.84)
	}
	// Rooftop overland cargo box at front of rack.
	mdlvnAddBox(mats.trim, 0, rackY+0.08, rackZ1-0.48, 1.38, 0.22, 0.62)

	// Curbside anodized aluminum roll-out awning housing on upper right roof rail.
	awningZ0 := zRear + 0.26
	awningZ1 := zCabBack - 0.06
	awningLen := awningZ1 - awningZ0
	awningMidZ := (awningZ0 + awningZ1) * 0.5
	awningY := roofY - 0.02
	mdlvnAddBox(mats.metal, hw+0.03, awningY, awningMidZ, 0.13, 0.14, awningLen)

	if opts.open {
		// Extended awning canopy sloping gently outward to +X with two vertical support poles grounded at Y = 0.
		canopyW := 1.65
		outerX := hw + 0.06 + canopyW
		outerY := awningY - 0.22
		midX := (hw + 0.06 + outerX) * 0.5
		midY := (awningY + outerY) * 0.5
		dirX := mdlvnNormalize3(mdlvnVec3{canopyW, outerY - awningY, 0})
		dirY := mdlvnNormalize3(mdlvnCross3(mdlvnVec3{0, 0, 1}, dirX))
		mdlvnAddOrientedBox(mats.accent, mdlvnVec3{midX, midY, awningMidZ}, dirX, dirY, mdlvnVec3{0, 0, 1}, canopyW, 0.025, awningLen-0.06)
		// Outer aluminum roller bar.
		mdlvnAddBox(mats.metal, outerX, outerY, awningMidZ, 0.06, 0.06, awningLen)
		// Two telescoping support legs down to ground (y = 0).
		for _, lz := range []float64{awningZ0 + 0.14, awningZ1 - 0.14} {
			mdlvnAddCylinder(mats.metal, mdlvnVec3{outerX, 0.0, lz}, mdlvnVec3{outerX, outerY, lz}, 0.022, 0.022, 8, 0)
			// Foot pad at y = 0.
			mdlvnAddBox(mats.trim, outerX, 0.015, lz, 0.10, 0.03, 0.10)
		}
	}

	// Interior camper storage boxes & gear parcels.
	mdlvnAddCargoParcels(mats, rng, -hw+0.12, hw-0.14, floorY+0.08, zRear+0.20, zCabBack-0.14)
}

type mdlvnPalette struct {
	bodyColor   [3]float32
	bodyRough   float32
	bodyMetal   float32
	accentColor [3]float32
}

func mdlvnPaletteForStyle(style string) mdlvnPalette {
	switch style {
	case "box":
		return mdlvnPalette{
			bodyColor:   [3]float32{0.91, 0.92, 0.94},
			bodyRough:   0.32,
			bodyMetal:   0.18,
			accentColor: [3]float32{0.12, 0.21, 0.38},
		}
	case "camper":
		return mdlvnPalette{
			bodyColor:   [3]float32{0.16, 0.30, 0.22},
			bodyRough:   0.36,
			bodyMetal:   0.22,
			accentColor: [3]float32{0.62, 0.54, 0.40},
		}
	default: // courier
		return mdlvnPalette{
			bodyColor:   [3]float32{0.94, 0.95, 0.96},
			bodyRough:   0.26,
			bodyMetal:   0.14,
			accentColor: [3]float32{0.14, 0.26, 0.48},
		}
	}
}

func mdlvnBuild(opts mdlvnOptions) (*scenemodel.Built, mdlvnReport, error) {
	mats := mdlvnNewMaterials()
	rng := mdlvnNewRNG(opts.seed)

	switch opts.style {
	case "courier":
		mdlvnBuildCourier(mats, rng, opts)
	case "box":
		mdlvnBuildBox(mats, rng, opts)
	case "camper":
		mdlvnBuildCamper(mats, rng, opts)
	default:
		return nil, mdlvnReport{}, fmt.Errorf("gen mesh deliveryvan: unsupported style %q", opts.style)
	}

	bMin, bMax, ok := mats.bounds()
	if !ok {
		return nil, mdlvnReport{}, errors.New("gen mesh deliveryvan: generated empty geometry")
	}

	// Ground strictly at Y = 0.
	if math.Abs(bMin[1]) > 1e-9 {
		for _, s := range mats.all() {
			s.translateY(-bMin[1])
		}
		bMax[1] -= bMin[1]
		bMin[1] = 0
	}

	// Optional target dimension scaling.
	sx, sy, sz := 1.0, 1.0, 1.0
	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]
	if opts.width > 0 && curW > 1e-7 {
		sx = opts.width / curW
	}
	if opts.height > 0 && curH > 1e-7 {
		sy = opts.height / curH
	}
	if opts.depth > 0 && curD > 1e-7 {
		sz = opts.depth / curD
	}
	if sx != 1.0 || sy != 1.0 || sz != 1.0 {
		for _, s := range mats.all() {
			s.scaleAxes(sx, sy, sz)
		}
		bMin, bMax, _ = mats.bounds()
		if math.Abs(bMin[1]) > 1e-9 {
			for _, s := range mats.all() {
				s.translateY(-bMin[1])
			}
			bMax[1] -= bMin[1]
			bMin[1] = 0
		}
	}

	pal := mdlvnPaletteForStyle(opts.style)

	headEmissive := math3d.Vec3{}
	tailEmissive := math3d.Vec3{}
	markEmissive := math3d.Vec3{}
	headColor := math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1.0}
	tailColor := math3d.Vec4{X: 0.45, Y: 0.06, Z: 0.06, W: 1.0}
	markColor := math3d.Vec4{X: 0.58, Y: 0.32, Z: 0.05, W: 1.0}
	if opts.lit {
		headColor = math3d.Vec4{X: 0.98, Y: 0.96, Z: 0.88, W: 1.0}
		headEmissive = math3d.Vec3{X: 2.2, Y: 2.1, Z: 1.8}
		tailColor = math3d.Vec4{X: 0.92, Y: 0.10, Z: 0.08, W: 1.0}
		tailEmissive = math3d.Vec3{X: 1.9, Y: 0.14, Z: 0.10}
		markColor = math3d.Vec4{X: 0.98, Y: 0.62, Z: 0.08, W: 1.0}
		markEmissive = math3d.Vec3{X: 1.6, Y: 0.88, Z: 0.12}
	}

	matDefs := []struct {
		sub *mdlvnSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.body,
			mat: scenemodel.Material{
				Name:      "deliveryvan_body",
				BaseColor: math3d.Vec4{X: pal.bodyColor[0], Y: pal.bodyColor[1], Z: pal.bodyColor[2], W: 1.0},
				Roughness: pal.bodyRough,
				Metallic:  pal.bodyMetal,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "deliveryvan_accent",
				BaseColor: math3d.Vec4{X: pal.accentColor[0], Y: pal.accentColor[1], Z: pal.accentColor[2], W: 1.0},
				Roughness: 0.48,
				Metallic:  0.10,
			},
		},
		{
			sub: mats.trim,
			mat: scenemodel.Material{
				Name:      "deliveryvan_trim",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0},
				Roughness: 0.82,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.metal,
			mat: scenemodel.Material{
				Name:      "deliveryvan_metal",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.74, Z: 0.77, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.86,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:      "deliveryvan_glass",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.18, Z: 0.22, W: 1.0},
				Roughness: 0.08,
				Metallic:  0.22,
			},
		},
		{
			sub: mats.cargo,
			mat: scenemodel.Material{
				Name:      "deliveryvan_cargo",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.52, Z: 0.34, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.solar,
			mat: scenemodel.Material{
				Name:      "deliveryvan_solar",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.14, Z: 0.28, W: 1.0},
				Roughness: 0.16,
				Metallic:  0.42,
			},
		},
		{
			sub: mats.headlight,
			mat: scenemodel.Material{
				Name:      "deliveryvan_headlight",
				BaseColor: headColor,
				Emissive:  headEmissive,
				Roughness: 0.12,
				Metallic:  0.10,
			},
		},
		{
			sub: mats.taillight,
			mat: scenemodel.Material{
				Name:      "deliveryvan_taillight",
				BaseColor: tailColor,
				Emissive:  tailEmissive,
				Roughness: 0.18,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.marker,
			mat: scenemodel.Material{
				Name:      "deliveryvan_marker",
				BaseColor: markColor,
				Emissive:  markEmissive,
				Roughness: 0.20,
				Metallic:  0.08,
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
	node := scene3d.NewNode("deliveryvan")
	if err := root.AddChild(node); err != nil {
		return nil, mdlvnReport{}, fmt.Errorf("gen mesh deliveryvan: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"deliveryvan": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "deliveryvan",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	cMin := mdlvnCleanVec3(bMin)
	cMax := mdlvnCleanVec3(bMax)
	rep := mdlvnReport{
		Style:     opts.style,
		Width:     mdlvnRound5(cMax[0] - cMin[0]),
		Depth:     mdlvnRound5(cMax[2] - cMin[2]),
		Height:    mdlvnRound5(cMax[1] - cMin[1]),
		Open:      opts.open,
		Lit:       opts.lit,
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

func mdlvnRound5(v float64) float64 {
	r := math.Round(v*1e5) / 1e5
	if r == 0 {
		return 0
	}
	return r
}

func mdlvnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mdlvnRound5(v[0]), mdlvnRound5(v[1]), mdlvnRound5(v[2])}
}

func mdlvnWriteGLB(outPath string, opts mdlvnOptions) (mdlvnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdlvnReport{}, errors.New("gen mesh deliveryvan: output path is required")
	}

	built, rep, err := mdlvnBuild(opts)
	if err != nil {
		return mdlvnReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdlvnReport{}, fmt.Errorf("gen mesh deliveryvan: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdlvnReport{}, fmt.Errorf("gen mesh deliveryvan: mkdir: %w", err)
	}
	if err := mdlvnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdlvnReport{}, fmt.Errorf("gen mesh deliveryvan: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mdlvnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdeliveryvan-*.tmp")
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
