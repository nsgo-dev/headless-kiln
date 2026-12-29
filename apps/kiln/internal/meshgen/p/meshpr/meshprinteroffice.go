package meshpr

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshprinterofficeCommand = &clikit.Command{
	Name:    "meshprinteroffice",
	Summary: "Generate procedural office copier, jammed copier, blueprint plotter, dot-matrix printer, desktop printer cart, and paper shredder GLBs",
	Define:  mprntDefine,
}

const (
	mprntDefaultStyle = "copier"
	mprntDefaultOpen  = false
	mprntDefaultLit   = true
	mprntDefaultPaper = true
	mprntDefaultSeed  = int64(1)

	mprntMinDim = 0.08
	mprntMaxDim = 6.0
)

type mprntOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Open     bool
	Lit      bool
	Paper    bool
	Seed     int64
}

type mprntReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        bool       `json:"open"`
	Lit         bool       `json:"lit"`
	Paper       bool       `json:"paper"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"has_emissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mprntResult struct {
	clikit.Result
	mprntReport
}

func mprntDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		open     bool
		lit      bool
		paper    bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mprntDefaultStyle, "printer `style`: copier, copier-jammed, plotter, dotmatrix, desktop, or shredder")
	fs.StringVar(&material, "material", "", "material `preset`: office, charcoal, beige, industrial, or cleanroom (empty uses style default)")
	fs.Float64Var(&width, "width", 0, "overall printer `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall printer `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall printer `height` in meters (0 uses style default)")
	clikit.OpenSwitchVar(fs, &open, "open", mprntDefaultOpen, "open `fraction`, 0 or 1: articulate scanner lid or print-zone hood open, extend paper trays, and pull out the shredder bin")
	fs.BoolVar(&lit, "lit", mprntDefaultLit, "enable emissive glowing LCD control panel and status indicator LEDs")
	fs.BoolVar(&paper, "paper", mprntDefaultPaper, "include stacked paper trays, rolled blueprint media, fanfold continuous paper, reams, or shredder waste")
	fs.Int64Var(&seed, "seed", mprntDefaultSeed, "deterministic PRNG `seed` for printhead position and paper sheet variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh printeroffice takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh printeroffice needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "copier", "copier-jammed", "plotter", "dotmatrix", "desktop", "shredder":
		default:
			return clikit.Usagef("-style must be copier, copier-jammed, plotter, dotmatrix, desktop, or shredder, got %q", style)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if matNorm != "" {
			switch matNorm {
			case "office", "charcoal", "beige", "industrial", "cleanroom":
			default:
				return clikit.Usagef("-material must be office, charcoal, beige, industrial, or cleanroom, got %q", material)
			}
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width < mprntMinDim || width > mprntMaxDim) {
			return clikit.Usagef("-width must be in [%v, %v], got %v", mprntMinDim, mprntMaxDim, width)
		}
		if visited["depth"] && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mprntMinDim || depth > mprntMaxDim) {
			return clikit.Usagef("-depth must be in [%v, %v], got %v", mprntMinDim, mprntMaxDim, depth)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height < mprntMinDim || height > mprntMaxDim) {
			return clikit.Usagef("-height must be in [%v, %v], got %v", mprntMinDim, mprntMaxDim, height)
		}

		opts := mprntOptions{
			Style:    styleNorm,
			Material: matNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Open:     open,
			Lit:      lit,
			Paper:    paper,
			Seed:     seed,
		}

		rep, err := mprntWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mprntResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshprinteroffice"},
			mprntReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, width=%.2f, depth=%.2f, height=%.2f, open=%t, lit=%t, paper=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Paper, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mprntDefaultDims(style string) (float64, float64, float64) {
	switch style {
	case "plotter":
		return 1.42, 0.68, 1.08
	case "dotmatrix":
		return 0.58, 0.42, 0.26
	case "desktop":
		return mprntDesktopRefW, mprntDesktopRefD, mprntDesktopRefH
	case "shredder":
		return mprntShredderRefW, mprntShredderRefD, mprntShredderRefH
	default:
		return 0.68, 0.70, 1.12
	}
}

func mprntDefaultMaterial(style string) string {
	switch style {
	case "plotter", "shredder":
		return "charcoal"
	case "dotmatrix":
		return "beige"
	default:
		return "office"
	}
}

// mprntRNG is a deterministic xorshift64* PRNG for repeatable procedural variation.
type mprntRNG struct {
	state uint64
}

func mprntNewRNG(seed int64) *mprntRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mprntRNG{state: s}
}

func (r *mprntRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mprntRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mprntRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mprntVec3 struct {
	x, y, z float64
}

func mprntNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mprntTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mprntNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func mprntCleanVec3(v [3]float64) [3]float64 {
	var out [3]float64
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-9 {
			out[i] = 0
		} else {
			out[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return out
}

func mprntRotateXYZ(v mprntVec3, rx, ry, rz float64) mprntVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v.y, v.z = v.y*c-v.z*s, v.y*s+v.z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v.x, v.z = v.x*c+v.z*s, -v.x*s+v.z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v.x, v.y = v.x*c-v.y*s, v.x*s+v.y*c
	}
	return v
}

// mprntPivotX rotates point p around a horizontal X-axis pivot (py, pz) by angle rx.
func mprntPivotX(p mprntVec3, py, pz, rx float64) mprntVec3 {
	if rx == 0 {
		return p
	}
	dy := p.y - py
	dz := p.z - pz
	c, s := math.Cos(rx), math.Sin(rx)
	return mprntVec3{
		x: p.x,
		y: py + dy*c - dz*s,
		z: pz + dy*s + dz*c,
	}
}

// mprntSubmesh accumulates indexed triangles with unit normals and UVs.
type mprntSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mprntSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mprntNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mprntSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mprntSubmesh) addQuad(a, b, c, d mprntVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mprntTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.addVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mprntSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mprntSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	xf := func(x, y, z float64) mprntVec3 {
		p := mprntRotateXYZ(mprntVec3{x, y, z}, rx, ry, rz)
		return mprntVec3{cx + p.x, cy + p.y, cz + p.z}
	}

	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +Z front
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -Z back
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +X right
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -X left
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +Y top
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -Y bottom
}

// addPivotedBox adds a box defined in local (unrotated) world coordinates and then pivots it around (py, pz) on the X axis.
func (m *mprntSubmesh) addPivotedBox(cx, cy, cz, sx, sy, sz, py, pz, rx float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	xf := func(x, y, z float64) mprntVec3 {
		return mprntPivotX(mprntVec3{cx + x, cy + y, cz + z}, py, pz, rx)
	}

	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1)
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1)
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1)
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1)
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1)
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1)
}

// addChamferedBox adds a box with 45-degree chamfered top/bottom edges for crisp industrial silhouettes.
func (m *mprntSubmesh) addChamferedBox(cx, cy, cz, sx, sy, sz, bevel float64) {
	maxB := math.Min(math.Min(sx, sy), sz) * 0.28
	b := math.Min(bevel, maxB)
	if b <= 1e-5 {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	// Core vertical body, narrower top/bottom caps, and side flanges.
	m.addBox(cx, cy, cz, sx, sy-2*b, sz-2*b)
	m.addBox(cx, cy, cz, sx-2*b, sy, sz-2*b)
	m.addBox(cx, cy, cz, sx-2*b, sy-2*b, sz)

	// 4 horizontal top/bottom bevel strips along X and Z.
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	// Top front bevel
	m.addQuad(
		mprntVec3{cx - hx + b, cy + hy - b, cz + hz},
		mprntVec3{cx + hx - b, cy + hy - b, cz + hz},
		mprntVec3{cx + hx - b, cy + hy, cz + hz - b},
		mprntVec3{cx - hx + b, cy + hy, cz + hz - b},
		0, 0, 1, 1,
	)
	// Top back bevel
	m.addQuad(
		mprntVec3{cx + hx - b, cy + hy - b, cz - hz},
		mprntVec3{cx - hx + b, cy + hy - b, cz - hz},
		mprntVec3{cx - hx + b, cy + hy, cz - hz + b},
		mprntVec3{cx + hx - b, cy + hy, cz - hz + b},
		0, 0, 1, 1,
	)
	// Top right bevel
	m.addQuad(
		mprntVec3{cx + hx, cy + hy - b, cz + hz - b},
		mprntVec3{cx + hx, cy + hy - b, cz - hz + b},
		mprntVec3{cx + hx - b, cy + hy, cz - hz + b},
		mprntVec3{cx + hx - b, cy + hy, cz + hz - b},
		0, 0, 1, 1,
	)
	// Top left bevel
	m.addQuad(
		mprntVec3{cx - hx, cy + hy - b, cz - hz + b},
		mprntVec3{cx - hx, cy + hy - b, cz + hz - b},
		mprntVec3{cx - hx + b, cy + hy, cz + hz - b},
		mprntVec3{cx - hx + b, cy + hy, cz - hz + b},
		0, 0, 1, 1,
	)
	// Vertical front-right, front-left, back-right, back-left chamfers.
	m.addQuad(
		mprntVec3{cx + hx - b, cy - hy + b, cz + hz},
		mprntVec3{cx + hx, cy - hy + b, cz + hz - b},
		mprntVec3{cx + hx, cy + hy - b, cz + hz - b},
		mprntVec3{cx + hx - b, cy + hy - b, cz + hz},
		0, 0, 1, 1,
	)
	m.addQuad(
		mprntVec3{cx - hx, cy - hy + b, cz + hz - b},
		mprntVec3{cx - hx + b, cy - hy + b, cz + hz},
		mprntVec3{cx - hx + b, cy + hy - b, cz + hz},
		mprntVec3{cx - hx, cy + hy - b, cz + hz - b},
		0, 0, 1, 1,
	)
	m.addQuad(
		mprntVec3{cx + hx, cy - hy + b, cz - hz + b},
		mprntVec3{cx + hx - b, cy - hy + b, cz - hz},
		mprntVec3{cx + hx - b, cy + hy - b, cz - hz},
		mprntVec3{cx + hx, cy + hy - b, cz - hz + b},
		0, 0, 1, 1,
	)
	m.addQuad(
		mprntVec3{cx - hx + b, cy - hy + b, cz - hz},
		mprntVec3{cx - hx, cy - hy + b, cz - hz + b},
		mprntVec3{cx - hx, cy + hy - b, cz - hz + b},
		mprntVec3{cx - hx + b, cy + hy - b, cz - hz},
		0, 0, 1, 1,
	)
}

func (m *mprntSubmesh) addCylinder(x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, capped bool) {
	if segs < 6 {
		segs = 6
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mprntNormalize3(
		refY*az-refZ*ay,
		refZ*ax-refX*az,
		refX*ay-refY*ax,
	)
	vx, vy, vz := mprntNormalize3(
		ay*uz-az*uy,
		az*ux-ax*uz,
		ax*uy-ay*ux,
	)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		nx, ny, nz := mprntNormalize3(rx+ax*slope, ry+ay*slope, rz+az*slope)

		ring0[i] = m.addVertex(x0+rx*r0, y0+ry*r0, z0+rz*r0, nx, ny, nz, t, 0)
		ring1[i] = m.addVertex(x1+rx*r1, y1+ry*r1, z1+rz*r1, nx, ny, nz, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if capped {
		if r0 > 1e-6 {
			c0 := m.addVertex(x0, y0, z0, -ax, -ay, -az, 0.5, 0.5)
			cap0 := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rx := ux*ca + vx*sa
				ry := uy*ca + vy*sa
				rz := uz*ca + vz*sa
				cap0[i] = m.addVertex(x0+rx*r0, y0+ry*r0, z0+rz*r0, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				m.addTri(c0, cap0[i+1], cap0[i])
			}
		}
		if r1 > 1e-6 {
			c1 := m.addVertex(x1, y1, z1, ax, ay, az, 0.5, 0.5)
			cap1 := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rx := ux*ca + vx*sa
				ry := uy*ca + vy*sa
				rz := uz*ca + vz*sa
				cap1[i] = m.addVertex(x1+rx*r1, y1+ry*r1, z1+rz*r1, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				m.addTri(c1, cap1[i], cap1[i+1])
			}
		}
	}
}

// addCurvedSheet extrudes a thin solid ribbon centered at xCenter with width along X,
// following a polyline of (y, z) points with given sheet thickness.
func (m *mprntSubmesh) addCurvedSheet(xCenter, width, thickness float64, profile [][2]float64) {
	n := len(profile)
	if n < 2 || width <= 1e-6 || thickness <= 1e-6 {
		return
	}
	hx := width * 0.5
	ht := thickness * 0.5

	topPts := make([][2]float64, n)
	botPts := make([][2]float64, n)
	for i := 0; i < n; i++ {
		var ty, tz float64
		switch {
		case i == 0:
			ty = profile[1][0] - profile[0][0]
			tz = profile[1][1] - profile[0][1]
		case i == n-1:
			ty = profile[n-1][0] - profile[n-2][0]
			tz = profile[n-1][1] - profile[n-2][1]
		default:
			ty = profile[i+1][0] - profile[i-1][0]
			tz = profile[i+1][1] - profile[i-1][1]
		}
		l := math.Sqrt(ty*ty + tz*tz)
		if l < 1e-9 {
			ty, tz = 1, 0
		} else {
			ty, tz = ty/l, tz/l
		}
		// Normal in YZ plane perpendicular to tangent (ty, tz).
		ny, nz := -tz, ty
		topPts[i] = [2]float64{profile[i][0] + ny*ht, profile[i][1] + nz*ht}
		botPts[i] = [2]float64{profile[i][0] - ny*ht, profile[i][1] - nz*ht}
	}

	xL, xR := xCenter-hx, xCenter+hx
	for i := 0; i < n-1; i++ {
		v0 := float64(i) / float64(n-1)
		v1 := float64(i+1) / float64(n-1)
		t0L := mprntVec3{xL, topPts[i][0], topPts[i][1]}
		t0R := mprntVec3{xR, topPts[i][0], topPts[i][1]}
		t1R := mprntVec3{xR, topPts[i+1][0], topPts[i+1][1]}
		t1L := mprntVec3{xL, topPts[i+1][0], topPts[i+1][1]}

		b0L := mprntVec3{xL, botPts[i][0], botPts[i][1]}
		b0R := mprntVec3{xR, botPts[i][0], botPts[i][1]}
		b1R := mprntVec3{xR, botPts[i+1][0], botPts[i+1][1]}
		b1L := mprntVec3{xL, botPts[i+1][0], botPts[i+1][1]}

		// Top face
		m.addQuad(t0L, t0R, t1R, t1L, 0, v0, 1, v1)
		// Bottom face
		m.addQuad(b0R, b0L, b1L, b1R, 0, v0, 1, v1)
		// Right edge
		m.addQuad(b0R, b1R, t1R, t0R, 0, v0, 1, v1)
		// Left edge
		m.addQuad(b1L, b0L, t0L, t1L, 0, v0, 1, v1)
	}
	// Start and end caps
	m.addQuad(
		mprntVec3{xL, botPts[0][0], botPts[0][1]},
		mprntVec3{xR, botPts[0][0], botPts[0][1]},
		mprntVec3{xR, topPts[0][0], topPts[0][1]},
		mprntVec3{xL, topPts[0][0], topPts[0][1]},
		0, 0, 1, 1,
	)
	m.addQuad(
		mprntVec3{xR, botPts[n-1][0], botPts[n-1][1]},
		mprntVec3{xL, botPts[n-1][0], botPts[n-1][1]},
		mprntVec3{xL, topPts[n-1][0], topPts[n-1][1]},
		mprntVec3{xR, topPts[n-1][0], topPts[n-1][1]},
		0, 0, 1, 1,
	)
}

type mprntMatSlot struct {
	name      string
	color     math3d.Vec4
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
	mesh      *mprntSubmesh
}

type mprntPalette struct {
	bodyColor     math3d.Vec4
	bodyRough     float32
	bodyMetal     float32
	accentColor   math3d.Vec4
	accentRough   float32
	accentMetal   float32
	metalColor    math3d.Vec4
	glassColor    math3d.Vec4
	paperColor    math3d.Vec4
	paperAccColor math3d.Vec4
	lcdBaseLit    math3d.Vec4
	lcdBaseUnlit  math3d.Vec4
	lcdEmissive   math3d.Vec3
	ledBaseLit    math3d.Vec4
	ledBaseUnlit  math3d.Vec4
	ledEmissive   math3d.Vec3
	warnBaseLit   math3d.Vec4
	warnBaseUnlit math3d.Vec4
	warnEmissive  math3d.Vec3
}

func mprntResolvePalette(material, style string) mprntPalette {
	p := mprntPalette{
		bodyColor:     math3d.Vec4{X: 0.86, Y: 0.87, Z: 0.89, W: 1},
		bodyRough:     0.42,
		bodyMetal:     0.06,
		accentColor:   math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.30, W: 1},
		accentRough:   0.48,
		accentMetal:   0.10,
		metalColor:    math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.83, W: 1},
		glassColor:    math3d.Vec4{X: 0.10, Y: 0.14, Z: 0.18, W: 1},
		paperColor:    math3d.Vec4{X: 0.95, Y: 0.95, Z: 0.93, W: 1},
		paperAccColor: math3d.Vec4{X: 0.16, Y: 0.45, Z: 0.78, W: 1},
		lcdBaseLit:    math3d.Vec4{X: 0.14, Y: 0.56, Z: 0.88, W: 1},
		lcdBaseUnlit:  math3d.Vec4{X: 0.12, Y: 0.16, Z: 0.19, W: 1},
		lcdEmissive:   math3d.Vec3{X: 0.18, Y: 0.72, Z: 1.15},
		ledBaseLit:    math3d.Vec4{X: 0.18, Y: 0.88, Z: 0.32, W: 1},
		ledBaseUnlit:  math3d.Vec4{X: 0.14, Y: 0.24, Z: 0.16, W: 1},
		ledEmissive:   math3d.Vec3{X: 0.15, Y: 1.15, Z: 0.35},
		warnBaseLit:   math3d.Vec4{X: 0.95, Y: 0.36, Z: 0.10, W: 1},
		warnBaseUnlit: math3d.Vec4{X: 0.28, Y: 0.14, Z: 0.12, W: 1},
		warnEmissive:  math3d.Vec3{X: 1.05, Y: 0.36, Z: 0.08},
	}

	switch material {
	case "charcoal":
		p.bodyColor = math3d.Vec4{X: 0.22, Y: 0.23, Z: 0.26, W: 1}
		p.bodyRough = 0.46
		p.bodyMetal = 0.14
		p.accentColor = math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.16, W: 1}
		p.accentRough = 0.52
		p.accentMetal = 0.12
	case "beige":
		p.bodyColor = math3d.Vec4{X: 0.81, Y: 0.77, Z: 0.67, W: 1}
		p.bodyRough = 0.54
		p.bodyMetal = 0.03
		p.accentColor = math3d.Vec4{X: 0.45, Y: 0.42, Z: 0.37, W: 1}
		p.accentRough = 0.56
		p.accentMetal = 0.06
		p.glassColor = math3d.Vec4{X: 0.20, Y: 0.17, Z: 0.14, W: 1}
		p.lcdBaseLit = math3d.Vec4{X: 0.36, Y: 0.76, Z: 0.38, W: 1}
		p.lcdEmissive = math3d.Vec3{X: 0.32, Y: 0.88, Z: 0.34}
	case "industrial":
		p.bodyColor = math3d.Vec4{X: 0.34, Y: 0.38, Z: 0.42, W: 1}
		p.bodyRough = 0.36
		p.bodyMetal = 0.55
		p.accentColor = math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.22, W: 1}
		p.accentRough = 0.42
		p.accentMetal = 0.35
		p.metalColor = math3d.Vec4{X: 0.70, Y: 0.72, Z: 0.74, W: 1}
	case "cleanroom":
		p.bodyColor = math3d.Vec4{X: 0.94, Y: 0.96, Z: 0.98, W: 1}
		p.bodyRough = 0.30
		p.bodyMetal = 0.08
		p.accentColor = math3d.Vec4{X: 0.42, Y: 0.50, Z: 0.58, W: 1}
		p.accentRough = 0.36
		p.accentMetal = 0.22
		p.metalColor = math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.91, W: 1}
	}

	if style == "dotmatrix" {
		// Classic green-bar continuous fanfold paper accent.
		p.paperAccColor = math3d.Vec4{X: 0.68, Y: 0.85, Z: 0.71, W: 1}
	} else if style == "plotter" {
		// Architectural blueprint cyan accent.
		p.paperAccColor = math3d.Vec4{X: 0.12, Y: 0.40, Z: 0.74, W: 1}
	}

	return p
}

type mprntBuilder struct {
	body     *mprntSubmesh
	accent   *mprntSubmesh
	rubber   *mprntSubmesh
	metal    *mprntSubmesh
	glass    *mprntSubmesh
	paper    *mprntSubmesh
	paperAcc *mprntSubmesh
	lcd      *mprntSubmesh
	led      *mprntSubmesh
	warn     *mprntSubmesh
}

func mprntNewBuilder() *mprntBuilder {
	return &mprntBuilder{
		body:     &mprntSubmesh{},
		accent:   &mprntSubmesh{},
		rubber:   &mprntSubmesh{},
		metal:    &mprntSubmesh{},
		glass:    &mprntSubmesh{},
		paper:    &mprntSubmesh{},
		paperAcc: &mprntSubmesh{},
		lcd:      &mprntSubmesh{},
		led:      &mprntSubmesh{},
		warn:     &mprntSubmesh{},
	}
}

func (b *mprntBuilder) allMeshes() []*mprntSubmesh {
	return []*mprntSubmesh{
		b.body, b.accent, b.rubber, b.metal, b.glass,
		b.paper, b.paperAcc, b.lcd, b.led, b.warn,
	}
}

// addCaster places a swivel caster wheel resting on y = 0 with top mounting plate at y = casterH.
func (b *mprntBuilder) addCaster(x, z, casterH float64) {
	wheelR := casterH * 0.38
	wheelW := wheelR * 0.72
	// Dual rubber wheel on X-aligned axle
	b.rubber.addCylinder(x-wheelW*0.5, wheelR, z, x+wheelW*0.5, wheelR, z, wheelR, wheelR, 12, true)
	// Metallic hub axle
	b.metal.addCylinder(x-wheelW*0.62, wheelR, z, x+wheelW*0.62, wheelR, z, wheelR*0.28, wheelR*0.28, 8, true)
	// Swivel fork yoke
	forkH := casterH - wheelR*1.15
	b.metal.addBox(x-wheelW*0.56, wheelR+forkH*0.42, z, wheelR*0.18, forkH*0.95, wheelR*0.75)
	b.metal.addBox(x+wheelW*0.56, wheelR+forkH*0.42, z, wheelR*0.18, forkH*0.95, wheelR*0.75)
	// Top stem and mounting plate
	b.metal.addCylinder(x, casterH*0.68, z, x, casterH, z, wheelR*0.36, wheelR*0.36, 10, true)
	b.metal.addBox(x, casterH-casterH*0.06, z, wheelR*1.6, casterH*0.12, wheelR*1.6)
}

// mprntBuildCopier constructs a standing multifunction office copier/printer. With jam set it stages a paper jam: the bottom cassette pulled out with a crumpled sheet, a messy spilling output stack, a sheet caught on the platen, the lid lifted, a warning-lamp signal tower, a jam banner on the screen and sheets scattered on the floor. Jam geometry only consumes seed values on the jammed path, so the plain copier output is unchanged.
func mprntBuildCopier(b *mprntBuilder, W, D, H float64, opts mprntOptions, rng *mprntRNG, jam bool) {
	casterH := math.Min(0.065, H*0.065)
	plinthH := H * 0.045
	plinthBot := casterH
	plinthTop := plinthBot + plinthH
	trayZoneTop := H * 0.56
	engineTop := H * 0.83
	scannerTop := H * 0.90
	lidH := H - scannerTop

	// 1. Four swivel casters at base corners.
	cxOff := W * 0.40
	czOff := D * 0.39
	b.addCaster(-cxOff, -czOff, casterH)
	b.addCaster(cxOff, -czOff, casterH)
	b.addCaster(-cxOff, czOff, casterH)
	b.addCaster(cxOff, czOff, casterH)

	// 2. Dark recessed base plinth.
	b.accent.addBox(0, plinthBot+plinthH*0.5, 0, W*0.94, plinthH, D*0.93)

	// 3. Lower paper-tray cabinet carcass.
	cabH := trayZoneTop - plinthTop
	cabCY := plinthTop + cabH*0.5
	b.body.addChamferedBox(0, cabCY, -D*0.03, W, cabH, D*0.94, math.Min(W, D)*0.025)

	// Side louver cooling vents on left & right cabinet walls.
	ventCount := 5
	for i := 0; i < ventCount; i++ {
		vy := plinthTop + cabH*(0.28+0.11*float64(i))
		b.accent.addBox(-W*0.503, vy, -D*0.10, W*0.012, cabH*0.032, D*0.34)
		b.accent.addBox(W*0.503, vy, -D*0.12, W*0.012, cabH*0.032, D*0.32)
	}

	// Rear power/data interface panel and cord stub.
	b.accent.addBox(W*0.20, plinthTop+cabH*0.36, -D*0.504, W*0.24, cabH*0.30, D*0.014)
	b.rubber.addCylinder(W*0.26, plinthTop+cabH*0.28, -D*0.508, W*0.26, plinthTop+cabH*0.28, -D*0.545, W*0.020, W*0.020, 10, true)

	// 4. Three stacked pull-out paper cassette drawers on the front (+Z).
	trayCount := 3
	trayGap := cabH * 0.032
	trayH := (cabH - trayGap*float64(trayCount+1)) / float64(trayCount)
	for i := 0; i < trayCount; i++ {
		ty := plinthTop + trayGap + trayH*0.5 + float64(i)*(trayH+trayGap)
		pullOut := 0.0
		if (opts.Open || jam) && i == trayCount-1 {
			pullOut = D * 0.16
		}
		faceZ := D*0.46 + pullOut
		// Drawer front fascia
		b.body.addChamferedBox(0, ty, faceZ, W*0.92, trayH, D*0.055, trayH*0.08)
		// Recessed handle grip & metallic bar
		b.accent.addBox(0, ty+trayH*0.14, faceZ+D*0.026, W*0.30, trayH*0.24, D*0.016)
		b.metal.addBox(0, ty+trayH*0.22, faceZ+D*0.034, W*0.26, trayH*0.07, D*0.012)
		// Paper size badge (A4 / Letter) & level window
		b.paperAcc.addBox(-W*0.34, ty+trayH*0.16, faceZ+D*0.030, W*0.11, trayH*0.18, D*0.008)
		b.glass.addBox(W*0.34, ty, faceZ+D*0.030, W*0.045, trayH*0.52, D*0.008)

		if pullOut > 0 {
			// Exposed drawer side walls & metallic slide rails
			trayBoxD := D * 0.34
			trayBoxZ := faceZ - trayBoxD*0.5
			b.accent.addBox(-W*0.43, ty-trayH*0.06, trayBoxZ, W*0.025, trayH*0.78, trayBoxD)
			b.accent.addBox(W*0.43, ty-trayH*0.06, trayBoxZ, W*0.025, trayH*0.78, trayBoxD)
			b.accent.addBox(0, ty-trayH*0.42, trayBoxZ, W*0.86, trayH*0.08, trayBoxD)
			b.metal.addBox(-W*0.448, ty-trayH*0.12, trayBoxZ, W*0.014, trayH*0.16, trayBoxD*0.96)
			b.metal.addBox(W*0.448, ty-trayH*0.12, trayBoxZ, W*0.014, trayH*0.16, trayBoxD*0.96)
			if opts.Paper {
				b.paper.addBox(0, ty-trayH*0.10, trayBoxZ+trayBoxD*0.06, W*0.78, trayH*0.52, trayBoxD*0.78)
				if jam {
					// Crumpled sheet bent up out of the misfed cassette
					b.paper.addRotatedBox(W*0.06, ty+trayH*0.32, faceZ-trayBoxD*0.30, W*0.34, H*0.003, trayBoxD*0.70, -0.42, 0.25, 0.14)
				}
			}
		}
	}

	// 5. Right-side manual bypass fold-out tray.
	bypassH := cabH * 0.42
	bypassY := trayZoneTop - bypassH*0.58
	if opts.Open {
		// Folded open at ~58 degrees on the right wall
		b.accent.addRotatedBox(W*0.50+bypassH*0.42, bypassY-bypassH*0.12, D*0.04, D*0.54, bypassH*0.07, bypassH*0.92, 0, math.Pi*0.5, -0.58)
		if opts.Paper {
			b.paper.addRotatedBox(W*0.50+bypassH*0.45, bypassY-bypassH*0.06, D*0.04, D*0.44, bypassH*0.025, bypassH*0.74, 0, math.Pi*0.5, -0.58)
		}
	} else {
		// Folded flush against right side
		b.accent.addBox(W*0.512, bypassY, D*0.04, W*0.024, bypassH, D*0.52)
		b.metal.addBox(W*0.526, bypassY+bypassH*0.34, D*0.04, W*0.008, bypassH*0.09, D*0.18)
	}

	// 6. Print engine upper chassis with open recessed center output catch cavity.
	engH := engineTop - trayZoneTop
	engCY := trayZoneTop + engH*0.5
	// Rear structural bridge column
	b.body.addBox(0, engCY, -D*0.26, W, engH, D*0.48)
	// Right side pillar
	b.body.addBox(W*0.41, engCY, D*0.20, W*0.18, engH, D*0.50)
	// Left side pillar (slimmer so output tray opens to front-left)
	b.body.addBox(-W*0.44, engCY, D*0.12, W*0.12, engH, D*0.36)
	// Dark interior cavity floor & rear exit wall
	b.rubber.addBox(-W*0.04, trayZoneTop+engH*0.08, D*0.18, W*0.72, engH*0.10, D*0.48)
	b.accent.addBox(-W*0.04, engCY, -D*0.015, W*0.70, engH*0.82, D*0.03)
	// Paper exit roller bar inside cavity
	b.rubber.addCylinder(-W*0.34, trayZoneTop+engH*0.34, D*0.02, W*0.26, trayZoneTop+engH*0.34, D*0.02, engH*0.075, engH*0.075, 10, true)
	b.metal.addCylinder(-W*0.36, trayZoneTop+engH*0.34, D*0.02, W*0.28, trayZoneTop+engH*0.34, D*0.02, engH*0.032, engH*0.032, 8, true)

	// Output catch tray extension flap (articulated when open).
	if opts.Open {
		b.accent.addRotatedBox(-W*0.04, trayZoneTop+engH*0.15, D*0.50, W*0.56, engH*0.045, D*0.20, -0.22, 0, 0)
	} else {
		b.accent.addBox(-W*0.04, trayZoneTop+engH*0.12, D*0.42, W*0.56, engH*0.045, D*0.08)
	}

	// Printed output stack inside the catch cavity.
	if opts.Paper {
		stackW := W * 0.44
		stackD := D * 0.34
		baseY := trayZoneTop + engH*0.14
		b.paper.addBox(-W*0.05, baseY+engH*0.035, D*0.20, stackW, engH*0.065, stackD)
		if jam {
			// Messy pile of misprinted sheets and one spilling over the catch tray lip
			for s := 0; s < 6; s++ {
				yaw := rng.rangeF(-0.24, 0.24)
				ox := rng.rangeF(-0.04, 0.04) * W
				oz := rng.rangeF(-0.04, 0.05) * D
				b.paper.addRotatedBox(-W*0.05+ox, baseY+engH*(0.078+0.016*float64(s)), D*0.20+oz, stackW, engH*0.010, stackD, 0, yaw, 0)
			}
			b.paper.addRotatedBox(-W*0.03, baseY+engH*0.20, D*0.46, stackW*0.9, H*0.003, stackD*1.1, 0.35, -0.18, 0.12)
		} else {
			// Two slightly skewed top freshly printed sheets
			for s := 0; s < 2; s++ {
				yaw := rng.rangeF(-0.08, 0.08)
				ox := rng.rangeF(-0.012, 0.012) * W
				oz := rng.rangeF(-0.012, 0.012) * D
				b.paper.addRotatedBox(-W*0.05+ox, baseY+engH*(0.078+0.018*float64(s)), D*0.20+oz, stackW, engH*0.012, stackD, 0, yaw, 0)
			}
		}
	}

	// Left-side external finisher output tray.
	finX := -W*0.50 - W*0.11
	finY := trayZoneTop + engH*0.42
	b.accent.addRotatedBox(finX, finY, D*0.04, W*0.24, engH*0.05, D*0.46, 0, 0, -0.18)
	b.metal.addBox(-W*0.50-W*0.02, finY-engH*0.06, D*0.04, W*0.04, engH*0.14, D*0.30)
	if opts.Paper {
		b.paper.addRotatedBox(finX+W*0.01, finY+engH*0.045, D*0.04, W*0.18, engH*0.035, D*0.36, 0, 0, -0.18)
	}

	// 7. Flatbed scanner deck & glass platen.
	scanH := scannerTop - engineTop
	scanCY := engineTop + scanH*0.5
	b.body.addChamferedBox(0, scanCY, 0, W*1.02, scanH, D*0.98, scanH*0.18)
	// Dark recessed scanner bed rim
	b.accent.addBox(0, scannerTop-scanH*0.08, 0, W*0.88, scanH*0.16, D*0.78)
	// Glossy flatbed glass platen
	b.glass.addBox(0, scannerTop-scanH*0.02, 0, W*0.82, scanH*0.05, D*0.72)
	// Optical scan carriage bar visible under the glass
	scanBarX := rng.rangeF(-0.28, 0.24) * W
	b.metal.addBox(scanBarX, scannerTop-scanH*0.10, 0, W*0.055, scanH*0.08, D*0.68)
	b.lcd.addBox(scanBarX, scannerTop-scanH*0.055, 0, W*0.018, scanH*0.02, D*0.64)
	if jam && opts.Paper {
		// Sheet caught diagonally on the platen glass
		b.paper.addRotatedBox(-W*0.06, scannerTop+H*0.004, D*0.06, W*0.36, H*0.003, D*0.45, 0.02, 0.34, -0.03)
	}

	// 8. Articulated scanner lid + Automatic Document Feeder (ADF).
	hingeY := scannerTop
	hingeZ := -D * 0.44
	lidAngle := 0.0
	if opts.Open {
		lidAngle = -0.64 // Negative rx lifts +Z front edge upward around X axis
	}
	if jam {
		// Left ajar on the jammed sheet, or raised wide when -open clears the jam
		lidAngle = -0.30
		if opts.Open {
			lidAngle = -0.96
		}
	}
	// Rear brushed-metal hinge knuckles (fixed)
	b.metal.addCylinder(-W*0.34, hingeY, hingeZ, -W*0.24, hingeY, hingeZ, scanH*0.18, scanH*0.18, 10, true)
	b.metal.addCylinder(W*0.24, hingeY, hingeZ, W*0.34, hingeY, hingeZ, scanH*0.18, scanH*0.18, 10, true)

	// Main scanner lid slab (pivoted)
	lidSlabH := lidH * 0.34
	b.body.addPivotedBox(0, scannerTop+lidSlabH*0.55, 0, W*1.00, lidSlabH, D*0.94, hingeY, hingeZ, lidAngle)
	// Underside white document backing pad
	b.paper.addPivotedBox(0, scannerTop+lidSlabH*0.06, 0, W*0.80, lidSlabH*0.14, D*0.70, hingeY, hingeZ, lidAngle)
	// Front lift handle lip
	b.accent.addPivotedBox(0, scannerTop+lidSlabH*0.45, D*0.475, W*0.34, lidSlabH*0.38, D*0.035, hingeY, hingeZ, lidAngle)

	// Raised ADF feeder unit on top-left of lid
	adfH := lidH * 0.64
	b.body.addPivotedBox(-W*0.22, scannerTop+lidSlabH+adfH*0.46, -D*0.02, W*0.50, adfH, D*0.74, hingeY, hingeZ, lidAngle)
	b.accent.addPivotedBox(-W*0.22, scannerTop+lidSlabH+adfH*0.90, -D*0.02, W*0.44, adfH*0.10, D*0.64, hingeY, hingeZ, lidAngle)
	// ADF input tray on top-right of lid
	b.accent.addPivotedBox(W*0.22, scannerTop+lidSlabH+adfH*0.28, -D*0.02, W*0.42, lidSlabH*0.24, D*0.60, hingeY, hingeZ, lidAngle)
	if opts.Paper && !jam {
		b.paper.addPivotedBox(W*0.20, scannerTop+lidSlabH+adfH*0.40, -D*0.02, W*0.34, lidSlabH*0.22, D*0.50, hingeY, hingeZ, lidAngle)
	}

	// 9. Front-right tilted LCD control panel console.
	panelW := W * 0.44
	panelH := scanH * 0.55
	panelD := D * 0.24
	panelX := W * 0.22
	panelY := engineTop + scanH*0.42
	panelZ := D * 0.56
	panelTilt := 0.52 // tilted toward viewer (+Z)

	// Mounting neck connecting console to scanner front
	b.accent.addBox(panelX, panelY-panelH*0.22, D*0.48, panelW*0.55, panelH*0.65, D*0.10)
	// Console outer housing
	b.accent.addRotatedBox(panelX, panelY, panelZ, panelW, panelH, panelD, panelTilt, 0, 0)

	// Helper to place elements on the tilted control panel top surface.
	placeOnPanel := func(sm *mprntSubmesh, lx, lz, sx, sy, sz float64) {
		off := mprntRotateXYZ(mprntVec3{lx, panelH*0.5 + sy*0.45, lz}, panelTilt, 0, 0)
		sm.addRotatedBox(panelX+off.x, panelY+off.y, panelZ+off.z, sx, sy, sz, panelTilt, 0, 0)
	}
	// Glowing LCD touchscreen on left two-thirds of console
	placeOnPanel(b.lcd, -panelW*0.15, 0, panelW*0.54, panelH*0.12, panelD*0.72)
	// Numeric keypad buttons (3x3 grid)
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			bx := panelW*0.20 + float64(c)*panelW*0.065
			bz := -panelD*0.24 + float64(r)*panelD*0.16
			placeOnPanel(b.body, bx, bz, panelW*0.045, panelH*0.14, panelD*0.10)
		}
	}
	// Big green Start button + red/amber Stop button + status LED strip
	placeOnPanel(b.led, panelW*0.36, panelD*0.22, panelW*0.11, panelH*0.18, panelD*0.22)
	placeOnPanel(b.warn, panelW*0.22, panelD*0.22, panelW*0.08, panelH*0.16, panelD*0.16)
	placeOnPanel(b.led, -panelW*0.38, -panelD*0.38, panelW*0.06, panelH*0.12, panelD*0.06)
	placeOnPanel(b.warn, -panelW*0.28, -panelD*0.38, panelW*0.06, panelH*0.12, panelD*0.06)

	if !jam {
		return
	}
	// Paper-jam banner across the touchscreen
	placeOnPanel(b.warn, -panelW*0.15, -panelD*0.22, panelW*0.46, panelH*0.16, panelD*0.10)

	// Warning-lamp signal tower on a bracket off the right scanner wall, clear of the lid swing
	towerX := W * 0.56
	towerZ := -D * 0.30
	towerR := math.Min(W, D) * 0.022
	b.accent.addCylinder(W*0.50, scanCY, towerZ, towerX+towerR, scanCY, towerZ, towerR*0.7, towerR*0.7, 10, true)
	b.accent.addCylinder(towerX, scanCY-scanH*0.4, towerZ, towerX, scannerTop+lidH*0.3, towerZ, towerR, towerR, 12, true)
	b.warn.addCylinder(towerX, scannerTop+lidH*0.3, towerZ, towerX, scannerTop+lidH*0.9, towerZ, towerR*1.1, towerR*1.1, 12, true)
	b.accent.addCylinder(towerX, scannerTop+lidH*0.9, towerZ, towerX, scannerTop+lidH*1.0, towerZ, towerR*1.15, towerR*1.15, 12, true)

	// Misfed sheets scattered on the floor around the front and sides
	if opts.Paper {
		sheetT := H * 0.0018
		for i := 0; i < 10; i++ {
			angle := rng.rangeF(-0.9, 0.9) * math.Pi
			dist := rng.rangeF(0.74, 1.26)
			px := math.Sin(angle) * dist * W
			pz := math.Abs(math.Cos(angle))*dist*D + D*0.19
			if i%3 == 0 {
				px = rng.rangeF(-0.84, 0.84) * W
				pz = rng.rangeF(0.66, 1.19) * D
			}
			yaw := rng.rangeF(0, 2*math.Pi)
			b.paper.addRotatedBox(px, sheetT*(0.5+0.22*float64(i)), pz, W*0.31, sheetT, D*0.41, 0, yaw, 0)
		}
	}
}

// mprntBuildPlotter constructs a wide-format architectural blueprint plotter on a wheeled stand.
func mprntBuildPlotter(b *mprntBuilder, W, D, H float64, opts mprntOptions, rng *mprntRNG) {
	casterH := math.Min(0.065, H*0.065)
	legX := W * 0.43
	footHalfD := D * 0.44
	beamBot := H * 0.68
	beamTop := H * 0.94
	beamH := beamTop - beamBot
	beamD := D * 0.46
	beamZ := -D * 0.04

	// 1. Four casters under left and right foot runners.
	b.addCaster(-legX, -footHalfD*0.84, casterH)
	b.addCaster(-legX, footHalfD*0.84, casterH)
	b.addCaster(legX, -footHalfD*0.84, casterH)
	b.addCaster(legX, footHalfD*0.84, casterH)

	// 2. Tubular brushed-metal A-frame floor stand.
	tubeR := math.Min(W, H) * 0.018
	runnerY := casterH + tubeR*1.1
	for _, side := range []float64{-1, 1} {
		x := side * legX
		// Horizontal foot runner
		b.metal.addCylinder(x, runnerY, -footHalfD, x, runnerY, footHalfD, tubeR*1.15, tubeR*1.15, 12, true)
		b.rubber.addCylinder(x, runnerY, -footHalfD-tubeR*0.6, x, runnerY, -footHalfD, tubeR*1.22, tubeR*1.22, 10, true)
		b.rubber.addCylinder(x, runnerY, footHalfD, x, runnerY, footHalfD+tubeR*0.6, tubeR*1.22, tubeR*1.22, 10, true)
		// Main vertical stanchion rising to beam
		b.metal.addCylinder(x, runnerY, beamZ, x, beamBot+beamH*0.15, beamZ, tubeR*1.25, tubeR*1.15, 12, true)
		// Angled front & rear A-frame braces
		b.metal.addCylinder(x, runnerY, footHalfD*0.72, x, beamBot*0.88, beamZ+beamD*0.12, tubeR*0.88, tubeR*0.88, 10, true)
		b.metal.addCylinder(x, runnerY, -footHalfD*0.72, x, beamBot*0.88, beamZ-beamD*0.12, tubeR*0.88, tubeR*0.88, 10, true)
		// Mounting saddle bracket under beam
		b.accent.addBox(x, beamBot-beamH*0.06, beamZ, tubeR*3.4, beamH*0.16, beamD*0.72)
	}
	// Horizontal crossbars tying left and right legs
	b.metal.addCylinder(-legX, H*0.24, beamZ-D*0.10, legX, H*0.24, beamZ-D*0.10, tubeR*0.95, tubeR*0.95, 12, true)
	b.metal.addCylinder(-legX, H*0.52, beamZ-D*0.04, legX, H*0.52, beamZ-D*0.04, tubeR*0.90, tubeR*0.90, 12, true)

	// 3. Suspended fabric media catch basket between the legs.
	basketFrontZ := footHalfD * 0.78
	basketRearZ := beamZ - D*0.06
	basketFrontY := H * 0.42
	basketRearY := H * 0.44
	// Front & rear catch rods
	b.metal.addCylinder(-legX, basketFrontY, basketFrontZ, legX, basketFrontY, basketFrontZ, tubeR*0.55, tubeR*0.55, 10, true)
	b.metal.addCylinder(-legX, basketRearY, basketRearZ, legX, basketRearY, basketRearZ, tubeR*0.55, tubeR*0.55, 10, true)
	// Side support arms holding front catch rod
	for _, side := range []float64{-1, 1} {
		x := side * legX
		b.metal.addCylinder(x, H*0.36, beamZ+D*0.08, x, basketFrontY, basketFrontZ, tubeR*0.55, tubeR*0.55, 8, true)
	}
	// Curved fabric catch sling
	slingProfile := [][2]float64{
		{basketRearY, basketRearZ},
		{H * 0.30, beamZ + D*0.05},
		{H * 0.25, beamZ + D*0.18},
		{H * 0.31, basketFrontZ - D*0.08},
		{basketFrontY, basketFrontZ},
	}
	b.accent.addCurvedSheet(0, W*0.80, 0.008, slingProfile)

	// 4. Wide horizontal plotter print-engine beam.
	beamCY := beamBot + beamH*0.5
	// Rear & lower beam chassis
	b.body.addChamferedBox(0, beamCY-beamH*0.12, beamZ-beamD*0.12, W*0.96, beamH*0.76, beamD*0.72, beamH*0.08)
	// Left & right sculpted end-cap pods
	podW := W * 0.115
	podH := beamH * 1.12
	podD := beamD * 1.14
	b.body.addChamferedBox(-W*0.5+podW*0.5, beamCY+beamH*0.03, beamZ+beamD*0.02, podW, podH, podD, beamH*0.08)
	b.body.addChamferedBox(W*0.5-podW*0.5, beamCY+beamH*0.03, beamZ+beamD*0.02, podW, podH, podD, beamH*0.08)
	// Left maintenance vent grille
	for i := 0; i < 4; i++ {
		b.accent.addBox(-W*0.503, beamBot+beamH*(0.28+0.14*float64(i)), beamZ, W*0.008, beamH*0.05, podD*0.55)
	}

	// 5. Internal print-zone platen, carriage guide rails, and sliding inkjet carriage.
	bayW := W - podW*2.0
	platenY := beamBot + beamH*0.36
	platenZ := beamZ + beamD*0.24
	// Dark vacuum platen & paper exit lip
	b.rubber.addBox(0, platenY, platenZ, bayW, beamH*0.10, beamD*0.36)
	b.accent.addBox(0, platenY-beamH*0.14, platenZ+beamD*0.20, bayW, beamH*0.14, beamD*0.14)
	// Dual polished steel carriage rails
	railY1 := beamBot + beamH*0.64
	railY2 := beamBot + beamH*0.80
	railZ := beamZ + beamD*0.14
	b.metal.addCylinder(-bayW*0.5, railY1, railZ, bayW*0.5, railY1, railZ, beamH*0.036, beamH*0.036, 10, true)
	b.metal.addCylinder(-bayW*0.5, railY2, railZ-beamD*0.04, bayW*0.5, railY2, railZ-beamD*0.04, beamH*0.030, beamH*0.030, 10, true)
	// Dark rubber drive belt
	b.rubber.addBox(0, (railY1+railY2)*0.5, railZ-beamD*0.08, bayW*0.98, beamH*0.045, beamD*0.025)

	// Inkjet printhead carriage (seed-varied X position along the rail)
	carrX := rng.rangeF(-0.28, 0.28) * bayW
	carrW := math.Min(bayW*0.14, 0.14)
	b.accent.addBox(carrX, (railY1+railY2)*0.5, railZ+beamD*0.06, carrW, beamH*0.42, beamD*0.24)
	b.metal.addBox(carrX, railY1-beamH*0.10, railZ+beamD*0.08, carrW*0.72, beamH*0.12, beamD*0.16)
	// 4 color ink cartridge caps on carriage
	for c := 0; c < 4; c++ {
		cx := carrX + (float64(c)-1.5)*(carrW*0.20)
		if c%2 == 0 {
			b.paperAcc.addBox(cx, railY2+beamH*0.06, railZ+beamD*0.06, carrW*0.14, beamH*0.12, beamD*0.12)
		} else {
			b.warn.addBox(cx, railY2+beamH*0.06, railZ+beamD*0.06, carrW*0.14, beamH*0.12, beamD*0.12)
		}
	}

	// 6. Articulated tinted acrylic print-zone viewing hood.
	hoodHingeY := beamTop + beamH*0.02
	hoodHingeZ := beamZ - beamD*0.12
	hoodAngle := 0.0
	if opts.Open {
		hoodAngle = -0.82 // Open upward to expose carriage and rails
	}
	// Top-front sloped transparent viewing window
	b.glass.addPivotedBox(0, beamTop-beamH*0.02, beamZ+beamD*0.22, bayW*0.96, beamH*0.06, beamD*0.56, hoodHingeY, hoodHingeZ, hoodAngle)
	// Front handle bar & side frame ribs on hood
	b.accent.addPivotedBox(0, beamTop-beamH*0.06, beamZ+beamD*0.50, bayW*0.98, beamH*0.12, beamD*0.06, hoodHingeY, hoodHingeZ, hoodAngle)
	b.accent.addPivotedBox(-bayW*0.48, beamTop-beamH*0.02, beamZ+beamD*0.22, bayW*0.025, beamH*0.08, beamD*0.56, hoodHingeY, hoodHingeZ, hoodAngle)
	b.accent.addPivotedBox(bayW*0.48, beamTop-beamH*0.02, beamZ+beamD*0.22, bayW*0.025, beamH*0.08, beamD*0.56, hoodHingeY, hoodHingeZ, hoodAngle)
	// Hinge knuckles
	b.metal.addCylinder(-bayW*0.40, hoodHingeY, hoodHingeZ, -bayW*0.32, hoodHingeY, hoodHingeZ, beamH*0.045, beamH*0.045, 8, true)
	b.metal.addCylinder(bayW*0.32, hoodHingeY, hoodHingeZ, bayW*0.40, hoodHingeY, hoodHingeZ, beamH*0.045, beamH*0.045, 8, true)

	// 7. Right-pod control panel with glowing LCD screen & status LEDs.
	ctrlX := W*0.5 - podW*0.5
	ctrlY := beamTop + beamH*0.06
	ctrlZ := beamZ + podD*0.38
	ctrlTilt := 0.58
	b.accent.addRotatedBox(ctrlX, ctrlY, ctrlZ, podW*0.86, beamH*0.22, podD*0.44, ctrlTilt, 0, 0)
	placeCtrl := func(sm *mprntSubmesh, lx, lz, sx, sy, sz float64) {
		off := mprntRotateXYZ(mprntVec3{lx, beamH*0.11 + sy*0.45, lz}, ctrlTilt, 0, 0)
		sm.addRotatedBox(ctrlX+off.x, ctrlY+off.y, ctrlZ+off.z, sx, sy, sz, ctrlTilt, 0, 0)
	}
	placeCtrl(b.lcd, 0, -podD*0.05, podW*0.66, beamH*0.05, podD*0.22)
	placeCtrl(b.led, -podW*0.22, podD*0.12, podW*0.12, beamH*0.06, podD*0.05)
	placeCtrl(b.warn, 0, podD*0.12, podW*0.10, beamH*0.06, podD*0.05)
	placeCtrl(b.body, podW*0.22, podD*0.12, podW*0.14, beamH*0.06, podD*0.06)

	// 8. Rear media roll spindle assembly & draped blueprint paper output.
	rollY := beamBot + beamH*0.26
	rollZ := beamZ - beamD*0.64
	rollR := math.Min(beamH*0.32, D*0.11)
	// Rear spindle holder arms
	for _, side := range []float64{-1, 1} {
		x := side * (bayW*0.48 + podW*0.12)
		b.accent.addBox(x, rollY, (beamZ-beamD*0.30+rollZ)*0.5, podW*0.22, beamH*0.22, math.Abs(rollZ-(beamZ-beamD*0.30))+rollR)
	}
	// Full-width metal spindle & rubber core hubs
	b.metal.addCylinder(-bayW*0.50, rollY, rollZ, bayW*0.50, rollY, rollZ, rollR*0.22, rollR*0.22, 10, true)
	b.rubber.addCylinder(-bayW*0.46, rollY, rollZ, -bayW*0.42, rollY, rollZ, rollR*0.72, rollR*0.72, 12, true)
	b.rubber.addCylinder(bayW*0.42, rollY, rollZ, bayW*0.46, rollY, rollZ, rollR*0.72, rollR*0.72, 12, true)

	if opts.Paper {
		// Rolled white blueprint media roll on rear spindle
		b.paper.addCylinder(-bayW*0.42, rollY, rollZ, bayW*0.42, rollY, rollZ, rollR, rollR, 18, true)
		// Printed architectural blueprint sheet curving out the front exit slot into the catch basket
		dropEndY := H * 0.34
		if opts.Open {
			dropEndY = H * 0.27
		}
		sheetW := bayW * 0.80
		bpProfile := [][2]float64{
			{platenY + beamH*0.04, platenZ + beamD*0.10},
			{platenY - beamH*0.04, platenZ + beamD*0.32},
			{beamBot - H*0.08, platenZ + beamD*0.44},
			{(beamBot + dropEndY) * 0.5, platenZ + beamD*0.38},
			{dropEndY, platenZ + beamD*0.26},
		}
		b.paper.addCurvedSheet(0, sheetW, 0.004, bpProfile)
		// Architectural blueprint cyan printed zone on the sheet face
		bpPrintProfile := [][2]float64{
			{platenY - beamH*0.08, platenZ + beamD*0.365},
			{beamBot - H*0.08, platenZ + beamD*0.446},
			{(beamBot + dropEndY) * 0.5, platenZ + beamD*0.386},
			{dropEndY + H*0.04, platenZ + beamD*0.300},
		}
		b.paperAcc.addCurvedSheet(0, sheetW*0.86, 0.002, bpPrintProfile)
	}
}

// mprntBuildDotMatrix constructs a retro desktop dot-matrix tractor-feed terminal printer.
func mprntBuildDotMatrix(b *mprntBuilder, W, D, H float64, opts mprntOptions, rng *mprntRNG) {
	footH := H * 0.075
	bodyBot := footH
	bodyTop := H * 0.66
	bodyH := bodyTop - bodyBot
	bodyCY := bodyBot + bodyH*0.5

	// 1. Four cylindrical rubber feet.
	footR := math.Min(W, D) * 0.045
	fxOff := W * 0.41
	fzOff := D * 0.39
	b.rubber.addCylinder(-fxOff, 0, -fzOff, -fxOff, footH, -fzOff, footR, footR*1.08, 10, true)
	b.rubber.addCylinder(fxOff, 0, -fzOff, fxOff, footH, -fzOff, footR, footR*1.08, 10, true)
	b.rubber.addCylinder(-fxOff, 0, fzOff, -fxOff, footH, fzOff, footR, footR*1.08, 10, true)
	b.rubber.addCylinder(fxOff, 0, fzOff, fxOff, footH, fzOff, footR, footR*1.08, 10, true)

	// 2. Retro stepped beige/putty chassis tub.
	// Lower base pan
	b.accent.addBox(0, bodyBot+bodyH*0.14, 0, W*0.96, bodyH*0.28, D*0.96)
	// Main rear/side walls leaving a recessed top print-carriage trough
	b.body.addChamferedBox(0, bodyCY+bodyH*0.06, -D*0.24, W, bodyH*0.88, D*0.52, H*0.025)
	b.body.addChamferedBox(-W*0.43, bodyCY+bodyH*0.06, D*0.14, W*0.14, bodyH*0.88, D*0.72, H*0.02)
	b.body.addChamferedBox(W*0.43, bodyCY+bodyH*0.06, D*0.14, W*0.14, bodyH*0.88, D*0.72, H*0.02)
	// Front sloped fascia apron
	b.body.addChamferedBox(0, bodyBot+bodyH*0.42, D*0.36, W, bodyH*0.72, D*0.28, H*0.025)
	// Dark interior trough floor
	b.rubber.addBox(0, bodyBot+bodyH*0.36, D*0.06, W*0.74, bodyH*0.12, D*0.38)

	// Classic retro horizontal cooling louver ribs on front-left fascia.
	for i := 0; i < 5; i++ {
		ly := bodyBot + bodyH*(0.28+0.11*float64(i))
		b.accent.addBox(-W*0.16, ly, D*0.503, W*0.54, bodyH*0.04, D*0.012)
	}

	// Rear Centronics parallel port, AC power socket, and rocker switch.
	b.metal.addBox(-W*0.22, bodyBot+bodyH*0.36, -D*0.506, W*0.16, bodyH*0.18, D*0.018)
	b.rubber.addBox(W*0.26, bodyBot+bodyH*0.36, -D*0.506, W*0.09, bodyH*0.20, D*0.016)
	b.warn.addBox(W*0.37, bodyBot+bodyH*0.38, -D*0.506, W*0.045, bodyH*0.16, D*0.018)

	// 3. Front-right membrane control panel with push buttons, status LEDs, and LCD readout.
	ctrlW := W * 0.28
	ctrlH := bodyH * 0.56
	ctrlX := W * 0.31
	ctrlY := bodyBot + bodyH*0.46
	ctrlZ := D * 0.502
	b.accent.addBox(ctrlX, ctrlY, ctrlZ, ctrlW, ctrlH, D*0.016)
	// Small glowing status readout strip
	b.lcd.addBox(ctrlX, ctrlY+ctrlH*0.22, ctrlZ+D*0.010, ctrlW*0.78, ctrlH*0.22, D*0.008)
	// 4 tactile membrane buttons (ONLINE, LF, FF, TEAR)
	for i := 0; i < 4; i++ {
		bx := ctrlX + (float64(i)-1.5)*(ctrlW*0.21)
		b.body.addBox(bx, ctrlY-ctrlH*0.22, ctrlZ+D*0.012, ctrlW*0.15, ctrlH*0.24, D*0.012)
	}
	// Status LEDs (POWER, ONLINE green; PAPER OUT amber)
	b.led.addBox(ctrlX-ctrlW*0.30, ctrlY-ctrlH*0.01, ctrlZ+D*0.012, ctrlW*0.09, ctrlH*0.09, D*0.008)
	b.led.addBox(ctrlX-ctrlW*0.12, ctrlY-ctrlH*0.01, ctrlZ+D*0.012, ctrlW*0.09, ctrlH*0.09, D*0.008)
	b.warn.addBox(ctrlX+ctrlW*0.06, ctrlY-ctrlH*0.01, ctrlZ+D*0.012, ctrlW*0.09, ctrlH*0.09, D*0.008)

	// 4. Right-side manual platen advance hand-knob.
	platenY := bodyTop - bodyH*0.08
	platenZ := -D * 0.04
	platenR := math.Min(H*0.11, D*0.075)
	// Shaft extending through right wall
	b.metal.addCylinder(W*0.44, platenY, platenZ, W*0.54, platenY, platenZ, platenR*0.32, platenR*0.32, 10, true)
	// Ribbed cylindrical platen wheel
	knobR := platenR * 1.45
	b.accent.addCylinder(W*0.525, platenY, platenZ, W*0.575, platenY, platenZ, knobR, knobR*0.92, 14, true)
	b.body.addCylinder(W*0.575, platenY, platenZ, W*0.585, platenY, platenZ, knobR*0.55, knobR*0.50, 12, true)

	// 5. Internal platen roller, carriage guide rod, 9-pin printhead + ribbon, tractor sprockets, tear bar.
	bayW := W * 0.72
	// Full-width matte rubber platen roller
	b.rubber.addCylinder(-bayW*0.5, platenY, platenZ, bayW*0.5, platenY, platenZ, platenR, platenR, 14, true)
	// Stainless steel carriage guide rod parallel to platen
	rodZ := platenZ + D*0.18
	rodY := platenY - platenR*0.35
	b.metal.addCylinder(-bayW*0.5, rodY, rodZ, bayW*0.5, rodY, rodZ, platenR*0.26, platenR*0.26, 10, true)
	// Serrated metal tear-off bar across the front of the platen bay
	b.metal.addBox(0, bodyTop+H*0.02, platenZ+D*0.26, bayW*0.98, H*0.022, D*0.03)

	// Printhead carriage with finned metal heatsink & black ink ribbon cassette
	headX := rng.rangeF(-0.26, 0.26) * bayW
	headW := bayW * 0.16
	b.accent.addBox(headX, rodY+platenR*0.45, rodZ, headW, H*0.18, D*0.11)
	// Finned heatsink ribs on top of printhead
	for f := -2; f <= 2; f++ {
		b.metal.addBox(headX+float64(f)*headW*0.16, rodY+platenR*1.15, rodZ, headW*0.07, H*0.08, D*0.09)
	}
	// Black ink ribbon cartridge spanning the front of the carriage
	b.rubber.addBox(0, rodY+platenR*0.25, rodZ+D*0.085, bayW*0.86, H*0.075, D*0.045)

	// Left & right tractor-feed sprocket units behind the platen
	tractZ := platenZ - D*0.14
	for _, side := range []float64{-1, 1} {
		tx := side * bayW * 0.42
		b.accent.addBox(tx, platenY+platenR*0.10, tractZ, bayW*0.09, H*0.16, D*0.12)
		b.metal.addCylinder(tx-bayW*0.03, platenY+platenR*0.20, tractZ, tx+bayW*0.03, platenY+platenR*0.20, tractZ, platenR*0.72, platenR*0.72, 10, true)
	}

	// 6. Articulated smoked acrylic acoustic cover lid.
	lidHingeY := bodyTop
	lidHingeZ := -D * 0.24
	lidAngle := 0.0
	if opts.Open {
		lidAngle = -0.72 // Tilted open ~41 degrees
	}
	lidTopH := H - bodyTop
	// Smoked acrylic main canopy
	b.glass.addPivotedBox(0, bodyTop+lidTopH*0.52, D*0.10, W*0.84, lidTopH*0.24, D*0.64, lidHingeY, lidHingeZ, lidAngle)
	// Side acoustic trim cheeks & front lift lip
	b.accent.addPivotedBox(-W*0.41, bodyTop+lidTopH*0.32, D*0.10, W*0.03, lidTopH*0.58, D*0.64, lidHingeY, lidHingeZ, lidAngle)
	b.accent.addPivotedBox(W*0.41, bodyTop+lidTopH*0.32, D*0.10, W*0.03, lidTopH*0.58, D*0.64, lidHingeY, lidHingeZ, lidAngle)
	b.accent.addPivotedBox(0, bodyTop+lidTopH*0.26, D*0.42, W*0.84, lidTopH*0.36, D*0.035, lidHingeY, lidHingeZ, lidAngle)
	// Rear hinge knuckles
	b.metal.addCylinder(-W*0.34, lidHingeY, lidHingeZ, -W*0.26, lidHingeY, lidHingeZ, H*0.032, H*0.032, 8, true)
	b.metal.addCylinder(W*0.26, lidHingeY, lidHingeZ, W*0.34, lidHingeY, lidHingeZ, H*0.032, H*0.032, 8, true)

	// Wire paper-separator guide frame at rear top
	wireR := H * 0.016
	b.metal.addCylinder(-bayW*0.38, bodyTop, -D*0.36, -bayW*0.38, H*1.12, -D*0.50, wireR, wireR, 8, true)
	b.metal.addCylinder(bayW*0.38, bodyTop, -D*0.36, bayW*0.38, H*1.12, -D*0.50, wireR, wireR, 8, true)
	b.metal.addCylinder(-bayW*0.38, H*1.12, -D*0.50, bayW*0.38, H*1.12, -D*0.50, wireR, wireR, 8, true)

	// 7. Continuous fanfold tractor-feed green-bar paper.
	if opts.Paper {
		paperW := bayW * 0.86
		reamD := D * 0.44
		reamH := H * 0.24
		reamZ := -D*0.50 - reamD*0.58
		// Grounded Z-fold input paper stack behind the printer
		b.paper.addBox(0, reamH*0.5, reamZ, paperW, reamH, reamD)
		// Subtle green-bar stripes on top of the stack
		for s := 0; s < 3; s++ {
			sz := reamZ + (float64(s)-1.0)*(reamD*0.28)
			b.paperAcc.addBox(0, reamH+0.0015, sz, paperW*0.86, 0.002, reamD*0.12)
		}

		// Continuous paper web feeding from rear stack over platen roller
		var webProfile [][2]float64
		if opts.Open {
			// Draped forward over the tear-off bar when acoustic cover is open
			webProfile = [][2]float64{
				{reamH, reamZ + reamD*0.25},
				{bodyTop * 0.85, -D * 0.40},
				{platenY + platenR*1.08, platenZ},
				{bodyTop + H*0.14, platenZ + D*0.22},
				{bodyTop + H*0.02, D * 0.50},
				{bodyBot + bodyH*0.18, D * 0.62},
			}
		} else {
			// Rising neatly out of the top slot over the rear wire paper guide
			webProfile = [][2]float64{
				{reamH, reamZ + reamD*0.25},
				{bodyTop * 0.85, -D * 0.40},
				{platenY + platenR*1.08, platenZ},
				{H * 1.06, -D * 0.12},
				{H * 1.14, -D * 0.42},
				{H * 0.78, -D * 0.62},
			}
		}
		b.paper.addCurvedSheet(0, paperW, 0.003, webProfile)

		// Green-bar tractor-feed accent band along the exposed web
		barProfile := webProfile[2:]
		b.paperAcc.addCurvedSheet(0, paperW*0.80, 0.0042, barProfile[1:len(barProfile)-1])
	}
}

// Reference footprints the desktop cart and shredder corner are laid out in; -width, -depth and -height scale each axis from them.
const (
	mprntDesktopRefW = 0.56
	mprntDesktopRefD = 0.48
	mprntDesktopRefH = 1.03

	mprntShredderRefW = 0.88
	mprntShredderRefD = 0.64
	mprntShredderRefH = 0.98
)

// addReam adds a sealed paper ream with a wrapper band, resting on yBase.
func (b *mprntBuilder) addReam(cx, yBase, cz, w, h, d, yaw float64) {
	b.paper.addRotatedBox(cx, yBase+h*0.5, cz, w, h, d, 0, yaw, 0)
	b.paperAcc.addRotatedBox(cx, yBase+h*0.5, cz, w*1.01, h*0.22, d*1.01, 0, yaw, 0)
}

// mprntBuildDesktop constructs a compact workgroup laser printer with a flatbed scanner on a two-shelf rolling cart.
func mprntBuildDesktop(b *mprntBuilder, W, D, H float64, opts mprntOptions, rng *mprntRNG) {
	sx, sy, sz := W/mprntDesktopRefW, H/mprntDesktopRefH, D/mprntDesktopRefD
	sr := math.Min(sx, sz)

	casterH := 0.046 * sy
	cartH := 0.64 * sy

	// 1. Four casters and tubular cart posts.
	b.addCaster(-W*0.42, -D*0.40, casterH)
	b.addCaster(W*0.42, -D*0.40, casterH)
	b.addCaster(-W*0.42, D*0.40, casterH)
	b.addCaster(W*0.42, D*0.40, casterH)
	for _, px := range []float64{-1, 1} {
		for _, pz := range []float64{-1, 1} {
			b.metal.addCylinder(px*W*0.44, casterH, pz*D*0.42, px*W*0.44, casterH+cartH, pz*D*0.42, 0.014*sr, 0.014*sr, 10, true)
		}
	}

	// 2. Lower storage shelf with side rails, and the top shelf.
	lowShelfY := casterH + 0.06*sy
	topShelfY := casterH + cartH
	lowShelfH := 0.024 * sy
	topShelfH := 0.026 * sy
	b.accent.addBox(0, lowShelfY, 0, W, lowShelfH, D)
	b.accent.addBox(0, topShelfY, 0, W, topShelfH, D)
	b.metal.addBox(-W*0.46, lowShelfY+0.08*sy, 0, 0.010*sx, 0.010*sy, D*0.86)
	b.metal.addBox(W*0.46, lowShelfY+0.08*sy, 0, 0.010*sx, 0.010*sy, D*0.86)

	// Spare reams on the lower shelf.
	if opts.Paper {
		reamH := 0.052 * sy
		reamW, reamD := W*0.39, D*0.62
		floor := lowShelfY + lowShelfH*0.5
		b.addReam(-W*0.21, floor, D*0.04, reamW, reamH, reamD, rng.rangeF(-0.04, 0.04))
		b.addReam(-W*0.21, floor+reamH, D*0.04, reamW, reamH, reamD, rng.rangeF(-0.04, 0.04))
		b.addReam(W*0.23, floor, -D*0.02, reamW, reamH, reamD, rng.rangeF(-0.05, 0.05))
	}

	// 3. Printer engine with a recessed front output bay.
	pw, pd := W*0.82, D*0.83
	pBase := topShelfY + topShelfH*0.5
	lowH := 0.15 * sy
	bayH := 0.07 * sy
	b.body.addBox(0, pBase+lowH*0.5, 0, pw, lowH, pd)
	b.body.addBox(0, pBase+lowH+bayH*0.5, -pd*0.225, pw, bayH, pd*0.55)
	b.body.addBox(-pw*0.46, pBase+lowH+bayH*0.5, pd*0.275, pw*0.08, bayH, pd*0.45)
	b.body.addBox(pw*0.46, pBase+lowH+bayH*0.5, pd*0.275, pw*0.08, bayH, pd*0.45)
	b.accent.addBox(0, pBase+lowH+0.005*sy, pd*0.275, pw*0.84, 0.01*sy, pd*0.45)

	// Front paper cassette, pulled out when open.
	cassPull := 0.0
	if opts.Open {
		cassPull = pd * 0.24
	}
	cassY := pBase + 0.045*sy
	cassH := 0.065 * sy
	b.accent.addBox(0, cassY, pd*0.5+0.009*sz+cassPull, pw*0.78, cassH, 0.018*sz)
	b.metal.addBox(0, cassY+cassH*0.18, pd*0.5+0.022*sz+cassPull, pw*0.24, cassH*0.14, 0.008*sz)
	if cassPull > 0 {
		b.accent.addBox(0, cassY-cassH*0.38, pd*0.5+cassPull*0.3, pw*0.74, cassH*0.12, cassPull*1.4)
		if opts.Paper {
			b.paper.addBox(0, cassY-cassH*0.10, pd*0.5+cassPull*0.25, pw*0.62, cassH*0.42, cassPull*1.1)
		}
	}

	// Printed output resting in the bay.
	if opts.Paper {
		sheetT := 0.0022 * sy
		floor := pBase + lowH + 0.01*sy
		for i := 0; i < 5; i++ {
			ox := rng.rangeF(-0.003, 0.003) * sx
			oz := rng.rangeF(-0.003, 0.003) * sz
			yaw := rng.rangeF(-0.02, 0.02)
			b.paper.addRotatedBox(ox, floor+sheetT*(float64(i)+0.5), pd*0.26+oz, W*0.375, sheetT*0.92, D*0.54, 0, yaw, 0)
		}
	}

	// 4. Flatbed scanner module with a recessed bed, scan carriage and glass platen.
	scanY := pBase + lowH + bayH
	scanBaseH := 0.06 * sy
	rimH := 0.02 * sy
	scanTop := scanY + scanBaseH + rimH
	b.body.addBox(0, scanY+scanBaseH*0.5, 0, pw*1.02, scanBaseH, pd*1.02)
	b.body.addBox(0, scanY+scanBaseH+rimH*0.5, -pd*0.45, pw*1.02, rimH, pd*0.12)
	b.body.addBox(0, scanY+scanBaseH+rimH*0.5, pd*0.45, pw*1.02, rimH, pd*0.12)
	b.body.addBox(-pw*0.45, scanY+scanBaseH+rimH*0.5, 0, pw*0.12, rimH, pd*0.78)
	b.body.addBox(pw*0.45, scanY+scanBaseH+rimH*0.5, 0, pw*0.12, rimH, pd*0.78)
	b.accent.addBox(0, scanY+scanBaseH+rimH*0.2, 0, pw*0.78, rimH*0.4, pd*0.78)
	barX := rng.rangeF(-0.14, 0.14) * W
	b.metal.addBox(barX, scanY+scanBaseH+rimH*0.55, 0, 0.028*sx, rimH*0.3, pd*0.72)
	b.lcd.addBox(barX, scanY+scanBaseH+rimH*0.75, 0, 0.012*sx, rimH*0.1, pd*0.66)
	b.glass.addBox(0, scanTop-0.003*sy, 0, pw*0.78, 0.006*sy, pd*0.78)

	// 5. Front tilted control strip with LCD, start button and status LED.
	stripW, stripH, stripD := pw*0.88, 0.024*sy, 0.075*sz
	stripY := scanY + scanBaseH*0.5
	stripZ := pd*0.5 + stripD*0.42
	stripTilt := 0.55
	b.accent.addRotatedBox(0, stripY, stripZ, stripW, stripH, stripD, stripTilt, 0, 0)
	placeOnStrip := func(sm *mprntSubmesh, lx, lz, bx, by, bz float64) {
		off := mprntRotateXYZ(mprntVec3{lx, stripH*0.5 + by*0.45, lz}, stripTilt, 0, 0)
		sm.addRotatedBox(off.x, stripY+off.y, stripZ+off.z, bx, by, bz, stripTilt, 0, 0)
	}
	placeOnStrip(b.lcd, -stripW*0.14, 0, stripW*0.27, stripH*0.25, stripD*0.56)
	placeOnStrip(b.led, stripW*0.30, 0, stripW*0.055, stripH*0.34, stripD*0.30)
	placeOnStrip(b.warn, stripW*0.40, 0, stripW*0.03, stripH*0.30, stripD*0.18)

	// 6. Hinged scanner lid with document backing pad.
	hingeZ := -pd * 0.48
	lidAngle := 0.0
	if opts.Open {
		lidAngle = -0.82
	}
	lidH := 0.032 * sy
	b.metal.addCylinder(-pw*0.32, scanTop, hingeZ, -pw*0.22, scanTop, hingeZ, lidH*0.45, lidH*0.45, 8, true)
	b.metal.addCylinder(pw*0.22, scanTop, hingeZ, pw*0.32, scanTop, hingeZ, lidH*0.45, lidH*0.45, 8, true)
	b.body.addPivotedBox(0, scanTop+lidH*0.5, 0, pw, lidH, pd*0.96, scanTop, hingeZ, lidAngle)
	b.paper.addPivotedBox(0, scanTop+0.002*sy, 0, pw*0.76, 0.004*sy, pd*0.72, scanTop, hingeZ, lidAngle)
}

// mprntBuildShredder constructs a heavy-duty office shredder on casters beside a recycling bin and a pallet of reams.
func mprntBuildShredder(b *mprntBuilder, W, D, H float64, opts mprntOptions, rng *mprntRNG) {
	sx, sy, sz := W/mprntShredderRefW, H/mprntShredderRefH, D/mprntShredderRefD
	// Layout positions are in reference meters, centered on the footprint.
	X := func(v float64) float64 { return v * sx }
	Y := func(v float64) float64 { return v * sy }
	Z := func(v float64) float64 { return (v - 0.15) * sz }

	// 1. Shredder cabinet on four casters.
	shX := -0.22
	sw, sd := 0.42, 0.34
	casterH := Y(0.046)
	b.addCaster(X(shX-sw*0.38), Z(-sd*0.36), casterH)
	b.addCaster(X(shX+sw*0.38), Z(-sd*0.36), casterH)
	b.addCaster(X(shX-sw*0.38), Z(sd*0.36), casterH)
	b.addCaster(X(shX+sw*0.38), Z(sd*0.36), casterH)

	cabH := 0.60
	baseY := 0.046
	b.body.addBox(X(shX-sw*0.44), Y(baseY+cabH*0.5), Z(0), X(sw*0.12), Y(cabH), sd*sz)
	b.body.addBox(X(shX+sw*0.44), Y(baseY+cabH*0.5), Z(0), X(sw*0.12), Y(cabH), sd*sz)
	b.body.addBox(X(shX), Y(baseY+cabH*0.5), Z(-sd*0.44), X(sw*0.76), Y(cabH), sd*0.12*sz)
	b.accent.addBox(X(shX), Y(baseY+0.015), Z(0), X(sw), Y(0.03), sd*sz)

	// 2. Pull-out waste bin with a fill-level window.
	binPull := 0.0
	if opts.Open {
		binPull = 0.16
	}
	binH := cabH - 0.06
	binBot := baseY + 0.03
	binFront := 0.02 + sd*0.42 + binPull
	b.body.addBox(X(shX), Y(binBot+binH*0.5), Z(0.02+binPull), X(sw*0.74), Y(binH), sd*0.84*sz)
	b.accent.addBox(X(shX), Y(binBot+binH-0.05), Z(binFront+0.01), X(sw*0.36), Y(0.024), 0.020*sz)
	winZ := Z(binFront + 0.004)
	winLo, winHi := binBot+binH*0.14, binBot+binH*0.78
	if opts.Paper {
		fillTop := binBot + binH*0.50
		b.paper.addBox(X(shX), Y((winLo+fillTop)*0.5), winZ, X(0.065), Y(fillTop-winLo), 0.008*sz)
		winLo = fillTop
	}
	b.glass.addBox(X(shX), Y((winLo+winHi)*0.5), winZ, X(0.065), Y(winHi-winLo), 0.008*sz)

	// Shredded strips heaped on the exposed part of a pulled-out bin.
	if opts.Paper && binPull > 0 {
		for i := 0; i < 8; i++ {
			px := shX + rng.rangeF(-0.11, 0.11)
			pz := sd*0.5 + rng.rangeF(0.02, binFront-sd*0.5-0.03)
			b.paper.addRotatedBox(X(px), Y(binBot+binH+0.004+0.003*float64(i)), Z(pz), X(0.008), Y(0.003), 0.11*sz, rng.rangeF(-0.3, 0.3), rng.rangeF(-1.2, 1.2), 0)
		}
	}

	// 3. Cutter head with tilted feed deck, throat slot and status LEDs.
	headY := baseY + cabH
	headH := 0.14
	b.accent.addBox(X(shX), Y(headY+headH*0.5), Z(0), X(sw*1.02), Y(headH), sd*1.02*sz)
	deckTilt := 0.12
	deckH := Y(0.024)
	deckY := Y(headY + headH + 0.01)
	deckZ := Z(-0.02)
	b.body.addRotatedBox(X(shX), deckY, deckZ, X(sw*0.94), deckH, sd*0.86*sz, deckTilt, 0, 0)
	placeOnDeck := func(sm *mprntSubmesh, lx, lz, bx, by, bz float64) {
		off := mprntRotateXYZ(mprntVec3{lx, deckH*0.5 + by*0.3, lz}, deckTilt, 0, 0)
		sm.addRotatedBox(X(shX)+off.x, deckY+off.y, deckZ+off.z, bx, by, bz, deckTilt, 0, 0)
	}
	placeOnDeck(b.rubber, 0, 0.04*sz, X(sw*0.72), Y(0.008), 0.022*sz)
	placeOnDeck(b.led, X(sw*0.32), sd*0.30*sz, X(0.020), Y(0.008), 0.014*sz)
	placeOnDeck(b.warn, X(sw*0.24), sd*0.30*sz, X(0.016), Y(0.008), 0.014*sz)

	// Sheet feeding into the throat.
	if opts.Paper {
		b.paper.addRotatedBox(X(shX), Y(headY+headH+0.11), Z(0.01), X(0.21), Y(0.18), 0.003*sz, -0.18, rng.rangeF(-0.04, 0.04), 0)
	}

	// 4. Open-top recycling bin with discarded sheets.
	rx := 0.26
	rw, rd, rh := 0.34, 0.26, 0.44
	b.paperAcc.addBox(X(rx), Y(0.015), Z(0), X(rw*0.88), Y(0.03), rd*0.88*sz)
	b.paperAcc.addBox(X(rx-rw*0.44), Y(rh*0.5), Z(0), X(0.022), Y(rh), rd*sz)
	b.paperAcc.addBox(X(rx+rw*0.44), Y(rh*0.5), Z(0), X(0.022), Y(rh), rd*sz)
	b.paperAcc.addBox(X(rx), Y(rh*0.5), Z(-rd*0.44), X(rw), Y(rh), 0.022*sz)
	b.paperAcc.addBox(X(rx), Y(rh*0.5), Z(rd*0.44), X(rw), Y(rh), 0.022*sz)
	// Rolled rim frame, open in the middle.
	b.accent.addBox(X(rx), Y(rh+0.012), Z(-rd*0.49), X(rw*1.06), Y(0.024), 0.04*sz)
	b.accent.addBox(X(rx), Y(rh+0.012), Z(rd*0.49), X(rw*1.06), Y(0.024), 0.04*sz)
	b.accent.addBox(X(rx-rw*0.49), Y(rh+0.012), Z(0), X(0.04), Y(0.024), rd*0.94*sz)
	b.accent.addBox(X(rx+rw*0.49), Y(rh+0.012), Z(0), X(0.04), Y(0.024), rd*0.94*sz)
	if opts.Paper {
		for i := 0; i < 6; i++ {
			px := rx + rng.rangeF(-0.05, 0.05)
			pz := rng.rangeF(-0.03, 0.03)
			py := 0.26 + float64(i)*0.032
			b.paper.addRotatedBox(X(px), Y(py), Z(pz), X(0.15), Y(0.003), 0.13*sz, rng.rangeF(-0.35, 0.35), rng.rangeF(-0.3, 0.3), rng.rangeF(-0.35, 0.35))
		}
	}

	// 5. Pallet of fresh reams beside the recycling bin.
	if opts.Paper {
		stackX, stackZ := 0.26, 0.30
		b.accent.addBox(X(stackX), Y(0.008), Z(stackZ), X(0.26), Y(0.016), 0.34*sz)
		for i := 0; i < 3; i++ {
			b.addReam(X(stackX), Y(0.016+float64(i)*0.052), Z(stackZ), X(0.22), Y(0.052), 0.30*sz, rng.rangeF(-0.05, 0.05))
		}
	}
}

func mprntBuild(opts mprntOptions) (*scenemodel.Built, mprntReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mprntDefaultStyle
	}
	switch style {
	case "copier", "copier-jammed", "plotter", "dotmatrix", "desktop", "shredder":
	default:
		return nil, mprntReport{}, fmt.Errorf("gen mesh printeroffice: unknown style %q", opts.Style)
	}

	material := strings.ToLower(strings.TrimSpace(opts.Material))
	if material == "" {
		material = mprntDefaultMaterial(style)
	}
	switch material {
	case "office", "charcoal", "beige", "industrial", "cleanroom":
	default:
		return nil, mprntReport{}, fmt.Errorf("gen mesh printeroffice: unknown material %q", opts.Material)
	}

	defW, defD, defH := mprntDefaultDims(style)
	W, D, H := opts.Width, opts.Depth, opts.Height
	if W <= 0 {
		W = defW
	}
	if D <= 0 {
		D = defD
	}
	if H <= 0 {
		H = defH
	}
	if math.IsNaN(W) || math.IsInf(W, 0) || W < mprntMinDim || W > mprntMaxDim {
		return nil, mprntReport{}, fmt.Errorf("gen mesh printeroffice: width out of range: %v", W)
	}
	if math.IsNaN(D) || math.IsInf(D, 0) || D < mprntMinDim || D > mprntMaxDim {
		return nil, mprntReport{}, fmt.Errorf("gen mesh printeroffice: depth out of range: %v", D)
	}
	if math.IsNaN(H) || math.IsInf(H, 0) || H < mprntMinDim || H > mprntMaxDim {
		return nil, mprntReport{}, fmt.Errorf("gen mesh printeroffice: height out of range: %v", H)
	}

	rng := mprntNewRNG(opts.Seed)
	b := mprntNewBuilder()

	switch style {
	case "copier":
		mprntBuildCopier(b, W, D, H, opts, rng, false)
	case "copier-jammed":
		mprntBuildCopier(b, W, D, H, opts, rng, true)
	case "plotter":
		mprntBuildPlotter(b, W, D, H, opts, rng)
	case "dotmatrix":
		mprntBuildDotMatrix(b, W, D, H, opts, rng)
	case "desktop":
		mprntBuildDesktop(b, W, D, H, opts, rng)
	case "shredder":
		mprntBuildShredder(b, W, D, H, opts, rng)
	}

	// Ground mesh so minY == 0 exactly.
	minY := math.Inf(1)
	for _, sm := range b.allMeshes() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range b.allMeshes() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	pal := mprntResolvePalette(material, style)
	lcdColor := pal.lcdBaseUnlit
	lcdEmit := math3d.Vec3{}
	ledColor := pal.ledBaseUnlit
	ledEmit := math3d.Vec3{}
	warnColor := pal.warnBaseUnlit
	warnEmit := math3d.Vec3{}
	if opts.Lit {
		lcdColor = pal.lcdBaseLit
		lcdEmit = pal.lcdEmissive
		ledColor = pal.ledBaseLit
		ledEmit = pal.ledEmissive
		warnColor = pal.warnBaseLit
		warnEmit = pal.warnEmissive
	}

	slots := []mprntMatSlot{
		{
			name:      "chassis_body",
			color:     pal.bodyColor,
			roughness: pal.bodyRough,
			metallic:  pal.bodyMetal,
			mesh:      b.body,
		},
		{
			name:      "chassis_accent",
			color:     pal.accentColor,
			roughness: pal.accentRough,
			metallic:  pal.accentMetal,
			mesh:      b.accent,
		},
		{
			name:      "dark_rubber",
			color:     math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1},
			roughness: 0.80,
			metallic:  0.02,
			mesh:      b.rubber,
		},
		{
			name:      "brushed_metal",
			color:     pal.metalColor,
			roughness: 0.26,
			metallic:  0.88,
			mesh:      b.metal,
		},
		{
			name:      "glass_acrylic",
			color:     pal.glassColor,
			roughness: 0.08,
			metallic:  0.12,
			mesh:      b.glass,
		},
		{
			name:      "paper_sheet",
			color:     pal.paperColor,
			roughness: 0.86,
			metallic:  0.0,
			mesh:      b.paper,
		},
		{
			name:      "paper_accent",
			color:     pal.paperAccColor,
			roughness: 0.72,
			metallic:  0.0,
			mesh:      b.paperAcc,
		},
		{
			name:      "emissive_lcd",
			color:     lcdColor,
			roughness: 0.14,
			metallic:  0.05,
			emissive:  lcdEmit,
			mesh:      b.lcd,
		},
		{
			name:      "emissive_led",
			color:     ledColor,
			roughness: 0.20,
			metallic:  0.05,
			emissive:  ledEmit,
			mesh:      b.led,
		},
		{
			name:      "emissive_warn",
			color:     warnColor,
			roughness: 0.22,
			metallic:  0.05,
			emissive:  warnEmit,
			mesh:      b.warn,
		},
	}

	var parts []scenemodel.Part
	var matNames []string
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.mesh.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   sl.mesh.indices,
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
		matNames = append(matNames, sl.name)
	}

	nodeName := "printeroffice_" + style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mprntReport{}, fmt.Errorf("gen mesh printeroffice: build scene graph: %w", err)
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

	rep := mprntReport{
		Style:       style,
		Material:    material,
		Width:       W,
		Depth:       D,
		Height:      H,
		Open:        opts.Open,
		Lit:         opts.Lit,
		Paper:       opts.Paper,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   mprntCleanVec3(bMin),
		BoundsMax:   mprntCleanVec3(bMax),
	}
	return built, rep, nil
}

func mprntWriteGLB(outPath string, opts mprntOptions) (mprntReport, error) {
	built, rep, err := mprntBuild(opts)
	if err != nil {
		return mprntReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mprntReport{}, fmt.Errorf("gen mesh printeroffice: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mprntReport{}, fmt.Errorf("gen mesh printeroffice: mkdir: %w", err)
	}
	if err := mprntWriteFileAtomic(outPath, glbBytes); err != nil {
		return mprntReport{}, fmt.Errorf("gen mesh printeroffice: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mprntWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshprinteroffice-*.tmp")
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
