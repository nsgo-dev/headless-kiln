package meshcr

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

const (
	mcrycDefaultStyle = "vertical"
	mcrycDefaultOpen  = 0.0
	mcrycDefaultLit   = true
	mcrycDefaultSeed  = int64(1)

	mcrycMinWidth  = 0.50
	mcrycMaxWidth  = 4.50
	mcrycMinDepth  = 0.50
	mcrycMaxDepth  = 4.00
	mcrycMinHeight = 0.60
	mcrycMaxHeight = 4.50
	mcrycMinOpen   = 0.0
	mcrycMaxOpen   = 1.0
)

var MeshcryochamberCommand = &clikit.Command{
	Name:    "meshcryochamber",
	Summary: "Generate procedural sci-fi cryosleep stasis pod, deep-space sleeper coffin, and industrial bio-cryo tank GLBs (vertical, horizontal, industrial)",
	Define:  mcrycDefine,
}

type mcrycOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Lit    bool
	Seed   int64
}

type mcrycReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        float64    `json:"open"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Materials   []string   `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mcrycResult struct {
	clikit.Result
	mcrycReport
}

func mcrycDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcrycDefaultStyle, "cryo chamber `style`: vertical, horizontal, or industrial")
	fs.Float64Var(&width, "width", 0, "chamber `width` in meters (0 uses style default; 0.50..4.50)")
	fs.Float64Var(&depth, "depth", 0, "chamber `depth` in meters (0 uses style default; 0.50..4.00)")
	fs.Float64Var(&height, "height", 0, "chamber `height` in meters (0 uses style default; 0.60..4.50)")
	fs.Float64Var(&open, "open", mcrycDefaultOpen, "frosted-glass canopy hatch `opening` factor (0.0 closed .. 1.0 open)")
	fs.BoolVar(&lit, "lit", mcrycDefaultLit, "enable glowing ice-blue stasis interior lights, frost rings, and vitals telemetry screen")
	fs.Int64Var(&seed, "seed", mcrycDefaultSeed, "deterministic PRNG `seed` for telemetry readouts, hose sag, and gauge angles")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cryochamber takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cryochamber needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mcrycValidStyle(style) {
			return clikit.Usagef("-style must be vertical, horizontal, or industrial, got %q", style)
		}

		if width != 0 && (math.IsNaN(width) || math.IsInf(width, 0) || width < mcrycMinWidth || width > mcrycMaxWidth) {
			return clikit.Usagef("-width must be 0 or in [%.2f, %.2f], got %v", mcrycMinWidth, mcrycMaxWidth, width)
		}
		if depth != 0 && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mcrycMinDepth || depth > mcrycMaxDepth) {
			return clikit.Usagef("-depth must be 0 or in [%.2f, %.2f], got %v", mcrycMinDepth, mcrycMaxDepth, depth)
		}
		if height != 0 && (math.IsNaN(height) || math.IsInf(height, 0) || height < mcrycMinHeight || height > mcrycMaxHeight) {
			return clikit.Usagef("-height must be 0 or in [%.2f, %.2f], got %v", mcrycMinHeight, mcrycMaxHeight, height)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < mcrycMinOpen || open > mcrycMaxOpen {
			return clikit.Usagef("-open must be in [%.1f, %.1f], got %v", mcrycMinOpen, mcrycMaxOpen, open)
		}

		opts := mcrycOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mcrycWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrycResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcryochamber"},
			mcrycReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcrycValidStyle(style string) bool {
	switch style {
	case "vertical", "horizontal", "industrial":
		return true
	default:
		return false
	}
}

func mcrycResolveDims(opts mcrycOptions) (float64, float64, float64) {
	w, d, h := 1.18, 1.08, 2.36
	switch opts.Style {
	case "horizontal":
		w, d, h = 2.28, 1.06, 1.18
	case "industrial":
		w, d, h = 1.58, 1.28, 2.44
	}
	if opts.Width > 0 {
		w = opts.Width
	}
	if opts.Depth > 0 {
		d = opts.Depth
	}
	if opts.Height > 0 {
		h = opts.Height
	}
	return w, d, h
}

// mcrycRNG is a deterministic xorshift64* PRNG for repeatable procedural detail.
type mcrycRNG struct {
	state uint64
}

func mcrycNewRNG(seed int64) *mcrycRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mcrycRNG{state: s}
}

func (r *mcrycRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mcrycRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mcrycRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mcrycVec3 struct {
	x, y, z float64
}

func mcrycNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mcrycTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mcrycNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func mcrycRotateXYZ(v mcrycVec3, rx, ry, rz float64) mcrycVec3 {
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

func mcrycRotateAroundY(p, pivot mcrycVec3, ang float64) mcrycVec3 {
	if ang == 0 {
		return p
	}
	c, s := math.Cos(ang), math.Sin(ang)
	dx, dz := p.x-pivot.x, p.z-pivot.z
	return mcrycVec3{
		x: pivot.x + dx*c + dz*s,
		y: p.y,
		z: pivot.z - dx*s + dz*c,
	}
}

func mcrycRotateAroundX(p, pivot mcrycVec3, ang float64) mcrycVec3 {
	if ang == 0 {
		return p
	}
	c, s := math.Cos(ang), math.Sin(ang)
	dy, dz := p.y-pivot.y, p.z-pivot.z
	return mcrycVec3{
		x: p.x,
		y: pivot.y + dy*c - dz*s,
		z: pivot.z + dy*s + dz*c,
	}
}

func mcrycCleanVec3(v [3]float64) [3]float64 {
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

// mcrycSubmesh accumulates indexed triangles with unit normals and UVs.
type mcrycSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcrycSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcrycNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcrycSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcrycSubmesh) addQuad(a, b, c, d mcrycVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mcrycTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.addVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mcrycSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mcrycSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	xf := func(x, y, z float64) mcrycVec3 {
		p := mcrycRotateXYZ(mcrycVec3{x, y, z}, rx, ry, rz)
		return mcrycVec3{cx + p.x, cy + p.y, cz + p.z}
	}

	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +Z
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -Z
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +X
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -X
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +Y
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -Y
}

// addChamferBox appends a vertical octagonal-chamfered box centered at (cx, cy, cz) with corner bevel c.
func (m *mcrycSubmesh) addChamferBox(cx, cy, cz, sx, sy, sz, c float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	maxC := math.Min(hx, hz) * 0.48
	if c > maxC {
		c = maxC
	}
	if c < 1e-5 {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}

	ring := [8][2]float64{
		{-hx + c, hz},
		{hx - c, hz},
		{hx, hz - c},
		{hx, -hz + c},
		{hx - c, -hz},
		{-hx + c, -hz},
		{-hx, -hz + c},
		{-hx, hz - c},
	}

	yBot, yTop := cy-hy, cy+hy
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		a := mcrycVec3{cx + ring[i][0], yBot, cz + ring[i][1]}
		b := mcrycVec3{cx + ring[j][0], yBot, cz + ring[j][1]}
		cPt := mcrycVec3{cx + ring[j][0], yTop, cz + ring[j][1]}
		d := mcrycVec3{cx + ring[i][0], yTop, cz + ring[i][1]}
		m.addQuad(a, b, cPt, d, float64(i)/8.0, 0, float64(i+1)/8.0, 1)
	}

	// Top cap (+Y)
	topCenter := m.addVertex(cx, yTop, cz, 0, 1, 0, 0.5, 0.5)
	topRing := make([]uint32, 8)
	for i := 0; i < 8; i++ {
		u := 0.5 + ring[i][0]/(2*hx)
		v := 0.5 + ring[i][1]/(2*hz)
		topRing[i] = m.addVertex(cx+ring[i][0], yTop, cz+ring[i][1], 0, 1, 0, u, v)
	}
	for i := 0; i < 8; i++ {
		m.addTri(topCenter, topRing[i], topRing[(i+1)%8])
	}

	// Bottom cap (-Y)
	botCenter := m.addVertex(cx, yBot, cz, 0, -1, 0, 0.5, 0.5)
	botRing := make([]uint32, 8)
	for i := 0; i < 8; i++ {
		u := 0.5 + ring[i][0]/(2*hx)
		v := 0.5 + ring[i][1]/(2*hz)
		botRing[i] = m.addVertex(cx+ring[i][0], yBot, cz+ring[i][1], 0, -1, 0, u, v)
	}
	for i := 0; i < 8; i++ {
		m.addTri(botCenter, botRing[(i+1)%8], botRing[i])
	}
}

// addCylinder appends a tapered cylinder/cone along the segment from p0 to p1.
func (m *mcrycSubmesh) addCylinder(x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, capped bool) {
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
	ux, uy, uz := mcrycNormalize3(
		refY*az-refZ*ay,
		refZ*ax-refX*az,
		refX*ay-refY*ax,
	)
	vx, vy, vz := mcrycNormalize3(
		ay*uz-az*uy,
		az*ux-ax*uz,
		ax*uy-ay*ux,
	)

	slope := (r0 - r1) / length
	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		nx, ny, nz := mcrycNormalize3(rx+ax*slope, ry+ay*slope, rz+az*slope)
		m.addVertex(x0+rx*r0, y0+ry*r0, z0+rz*r0, nx, ny, nz, t, 0)
		m.addVertex(x1+rx*r1, y1+ry*r1, z1+rz*r1, nx, ny, nz, t, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		m.addTri(i0, i0+2, i0+3)
		m.addTri(i0, i0+3, i0+1)
	}

	if capped {
		if r0 > 1e-7 {
			c0 := m.addVertex(x0, y0, z0, -ax, -ay, -az, 0.5, 0.5)
			ring0 := uint32(len(m.positions))
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rx := ux*ca + vx*sa
				ry := uy*ca + vy*sa
				rz := uz*ca + vz*sa
				m.addVertex(x0+rx*r0, y0+ry*r0, z0+rz*r0, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				m.addTri(c0, ring0+uint32(i+1), ring0+uint32(i))
			}
		}
		if r1 > 1e-7 {
			c1 := m.addVertex(x1, y1, z1, ax, ay, az, 0.5, 0.5)
			ring1 := uint32(len(m.positions))
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rx := ux*ca + vx*sa
				ry := uy*ca + vy*sa
				rz := uz*ca + vz*sa
				m.addVertex(x1+rx*r1, y1+ry*r1, z1+rz*r1, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				m.addTri(c1, ring1+uint32(i), ring1+uint32(i+1))
			}
		}
	}
}

func (m *mcrycSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	baseIdx := uint32(len(m.positions))
	for j := 0; j <= latSegs; j++ {
		v := float64(j) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= lonSegs; i++ {
			u := float64(i) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			m.addVertex(cx+rx*nx, cy+ry*ny, cz+rz*nz, nx/rx, ny/ry, nz/rz, u, v)
		}
	}
	stride := uint32(lonSegs + 1)
	for j := 0; j < latSegs; j++ {
		for i := 0; i < lonSegs; i++ {
			a := baseIdx + uint32(j)*stride + uint32(i)
			b := a + stride
			c := b + 1
			d := a + 1
			if j > 0 {
				m.addTri(a, d, b)
			}
			if j < latSegs-1 {
				m.addTri(d, c, b)
			}
		}
	}
}

// addTorusY appends a horizontal ring (around Y axis) centered at (cx, cy, cz).
func (m *mcrycSubmesh) addTorusY(cx, cy, cz, majorRX, majorRZ, minorR float64, majSegs, minSegs int) {
	if majSegs < 8 {
		majSegs = 8
	}
	if minSegs < 6 {
		minSegs = 6
	}
	baseIdx := uint32(len(m.positions))
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx, rz := majorRX*ca, majorRZ*sa
		nx0, _, nz0 := mcrycNormalize3(ca/majorRX, 0, sa/majorRZ)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			px := cx + rx + nx0*minorR*cp
			py := cy + minorR*sp
			pz := cz + rz + nz0*minorR*cp
			m.addVertex(px, py, pz, nx0*cp, sp, nz0*cp, u, v)
		}
	}
	stride := uint32(minSegs + 1)
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

// addArcShellY appends a vertical curved cylindrical/elliptical shell segment from ang0 to ang1 (0 = +Z, +pi/2 = +X),
// optionally rotated around pivot by pivotRotY.
func (m *mcrycSubmesh) addArcShellY(cx, y0, y1, cz, rx, rz, thickness, ang0, ang1 float64, segs int, pivot mcrycVec3, pivotRotY float64) {
	if segs < 4 {
		segs = 4
	}
	rInX := math.Max(1e-4, rx-thickness)
	rInZ := math.Max(1e-4, rz-thickness)

	xf := func(p mcrycVec3) mcrycVec3 {
		return mcrycRotateAroundY(p, pivot, pivotRotY)
	}

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := ang0 + (ang1-ang0)*t0
		a1 := ang0 + (ang1-ang0)*t1

		s0, c0 := math.Sin(a0), math.Cos(a0)
		s1, c1 := math.Sin(a1), math.Cos(a1)

		// Outer face
		o00 := xf(mcrycVec3{cx + rx*s0, y0, cz + rz*c0})
		o10 := xf(mcrycVec3{cx + rx*s1, y0, cz + rz*c1})
		o11 := xf(mcrycVec3{cx + rx*s1, y1, cz + rz*c1})
		o01 := xf(mcrycVec3{cx + rx*s0, y1, cz + rz*c0})
		m.addQuad(o00, o10, o11, o01, t0, 0, t1, 1)

		// Inner face
		i00 := xf(mcrycVec3{cx + rInX*s0, y0, cz + rInZ*c0})
		i10 := xf(mcrycVec3{cx + rInX*s1, y0, cz + rInZ*c1})
		i11 := xf(mcrycVec3{cx + rInX*s1, y1, cz + rInZ*c1})
		i01 := xf(mcrycVec3{cx + rInX*s0, y1, cz + rInZ*c0})
		m.addQuad(i10, i00, i01, i11, t0, 0, t1, 1)

		// Top rim
		m.addQuad(o01, o11, i11, i01, t0, 0, t1, 1)
		// Bottom rim
		m.addQuad(i00, i10, o10, o00, t0, 0, t1, 1)

		if i == 0 {
			m.addQuad(i00, o00, o01, i01, 0, 0, 1, 1)
		}
		if i == segs-1 {
			m.addQuad(o10, i10, i11, o11, 0, 0, 1, 1)
		}
	}
}

// addArcShellX appends a horizontal vaulted canopy shell along X in [x0, x1] centered at (cy, cz) with radii (ry, rz),
// curving from ang0 to ang1 (0 = +Y, +pi/2 = +Z), optionally rotated around X pivot.
func (m *mcrycSubmesh) addArcShellX(x0, x1, cy, cz, ry, rz, thickness, ang0, ang1 float64, segs int, pivot mcrycVec3, pivotRotX float64) {
	if segs < 4 {
		segs = 4
	}
	rInY := math.Max(1e-4, ry-thickness)
	rInZ := math.Max(1e-4, rz-thickness)

	xf := func(p mcrycVec3) mcrycVec3 {
		return mcrycRotateAroundX(p, pivot, pivotRotX)
	}

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := ang0 + (ang1-ang0)*t0
		a1 := ang0 + (ang1-ang0)*t1

		s0, c0 := math.Sin(a0), math.Cos(a0)
		s1, c1 := math.Sin(a1), math.Cos(a1)

		// Outer face
		o00 := xf(mcrycVec3{x0, cy + ry*c0, cz + rz*s0})
		o10 := xf(mcrycVec3{x1, cy + ry*c0, cz + rz*s0})
		o11 := xf(mcrycVec3{x1, cy + ry*c1, cz + rz*s1})
		o01 := xf(mcrycVec3{x0, cy + ry*c1, cz + rz*s1})
		m.addQuad(o00, o01, o11, o10, t0, 0, t1, 1)

		// Inner face
		i00 := xf(mcrycVec3{x0, cy + rInY*c0, cz + rInZ*s0})
		i10 := xf(mcrycVec3{x1, cy + rInY*c0, cz + rInZ*s0})
		i11 := xf(mcrycVec3{x1, cy + rInY*c1, cz + rInZ*s1})
		i01 := xf(mcrycVec3{x0, cy + rInY*c1, cz + rInZ*s1})
		m.addQuad(i10, i11, i01, i00, t0, 0, t1, 1)

		// Left end cap (-X)
		m.addQuad(o00, i00, i01, o01, t0, 0, t1, 1)
		// Right end cap (+X)
		m.addQuad(i10, o10, o11, i11, t0, 0, t1, 1)

		if i == 0 {
			m.addQuad(i00, o00, o10, i10, 0, 0, 1, 1)
		}
		if i == segs-1 {
			m.addQuad(o01, i01, i11, o11, 0, 0, 1, 1)
		}
	}
}

// addRibbedHose appends a flexible cryogenic hose with corrugated ribs along pts.
func (m *mcrycSubmesh) addRibbedHose(pts []mcrycVec3, r float64, segs int) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i+1 < len(pts); i++ {
		a, b := pts[i], pts[i+1]
		m.addCylinder(a.x, a.y, a.z, b.x, b.y, b.z, r, r, segs, false)
		dx, dy, dz := b.x-a.x, b.y-a.y, b.z-a.z
		segLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
		ribs := int(segLen / (r * 2.2))
		if ribs < 1 {
			ribs = 1
		}
		for k := 1; k <= ribs; k++ {
			t := float64(k) / float64(ribs+1)
			t0 := math.Max(0, t-0.12)
			t1 := math.Min(1, t+0.12)
			p0x, p0y, p0z := a.x+dx*t0, a.y+dy*t0, a.z+dz*t0
			p1x, p1y, p1z := a.x+dx*t1, a.y+dy*t1, a.z+dz*t1
			m.addCylinder(p0x, p0y, p0z, p1x, p1y, p1z, r*1.26, r*1.26, segs, true)
		}
		if i > 0 {
			m.addSphere(a.x, a.y, a.z, r*1.12, r*1.12, r*1.12, 4, segs)
		}
	}
}

// mcrycBuilder collects all material submeshes for a cryo chamber.
type mcrycBuilder struct {
	hull     mcrycSubmesh
	frame    mcrycSubmesh
	chrome   mcrycSubmesh
	glass    mcrycSubmesh
	cushion  mcrycSubmesh
	rubber   mcrycSubmesh
	accent   mcrycSubmesh
	emissive mcrycSubmesh
	status   mcrycSubmesh
}

func (b *mcrycBuilder) allSubmeshes() []*mcrycSubmesh {
	return []*mcrycSubmesh{
		&b.hull,
		&b.frame,
		&b.chrome,
		&b.glass,
		&b.cushion,
		&b.rubber,
		&b.accent,
		&b.emissive,
		&b.status,
	}
}

func (b *mcrycBuilder) groundToZero() {
	minY := math.Inf(1)
	for _, s := range b.allSubmeshes() {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(-minY)
	for _, s := range b.allSubmeshes() {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

// mcrycAddVitalsConsole builds a diagnostic vitals monitor console with telemetry bars & status LEDs.
func mcrycAddVitalsConsole(b *mcrycBuilder, cx, cy, cz, w, h, d, tiltX, yawY float64, rng *mcrycRNG) {
	xf := func(lx, ly, lz float64) mcrycVec3 {
		p := mcrycRotateXYZ(mcrycVec3{lx, ly, lz}, tiltX, yawY, 0)
		return mcrycVec3{cx + p.x, cy + p.y, cz + p.z}
	}
	// Outer housing bezel
	b.frame.addRotatedBox(cx, cy, cz, w, h, d, tiltX, yawY, 0)
	// Chrome trim collar around screen
	pTop := xf(0, h*0.44, d*0.52)
	pBot := xf(0, -h*0.44, d*0.52)
	b.chrome.addRotatedBox(pTop.x, pTop.y, pTop.z, w*0.92, h*0.06, d*0.18, tiltX, yawY, 0)
	b.chrome.addRotatedBox(pBot.x, pBot.y, pBot.z, w*0.92, h*0.06, d*0.18, tiltX, yawY, 0)

	// Emissive telemetry screen backing
	pScr := xf(0, h*0.08, d*0.52)
	b.emissive.addRotatedBox(pScr.x, pScr.y, pScr.z, w*0.80, h*0.56, d*0.08, tiltX, yawY, 0)

	// Raised telemetry bar-graph columns inside screen
	bars := 5
	for i := 0; i < bars; i++ {
		t := (float64(i)/float64(bars-1) - 0.5) * 0.64
		bh := h * rng.rangeF(0.14, 0.38)
		pb := xf(w*t, -h*0.10+bh*0.5, d*0.58)
		b.status.addRotatedBox(pb.x, pb.y, pb.z, w*0.08, bh, d*0.05, tiltX, yawY, 0)
	}

	// Tactile keypad row below screen
	for i := 0; i < 4; i++ {
		tx := (float64(i)/3.0 - 0.5) * 0.66
		pk := xf(w*tx, -h*0.30, d*0.54)
		b.accent.addRotatedBox(pk.x, pk.y, pk.z, w*0.12, h*0.10, d*0.10, tiltX, yawY, 0)
	}
}

// mcrycAddLN2Canister builds a pressurized liquid-nitrogen cylinder with dome cap, mounting bands & valve.
func mcrycAddLN2Canister(b *mcrycBuilder, cx, y0, y1, cz, r float64) {
	bodyY0 := y0 + r*0.55
	bodyY1 := y1 - r*0.85
	if bodyY1 <= bodyY0+0.02 {
		bodyY1 = bodyY0 + 0.05
	}
	// Main tank body
	b.accent.addCylinder(cx, bodyY0, cz, cx, bodyY1, cz, r, r, 14, true)
	// Bottom & top domes
	b.accent.addSphere(cx, bodyY0, cz, r, r*0.55, r, 5, 14)
	b.accent.addSphere(cx, bodyY1, cz, r, r*0.70, r, 5, 14)
	// Structural clamping bands
	for _, f := range []float64{0.22, 0.78} {
		yy := bodyY0 + (bodyY1-bodyY0)*f
		b.frame.addCylinder(cx, yy-0.018, cz, cx, yy+0.018, cz, r*1.08, r*1.08, 14, true)
	}
	// Chrome valve neck & handwheel
	vTop := bodyY1 + r*0.95
	b.chrome.addCylinder(cx, bodyY1+r*0.55, cz, cx, vTop, cz, r*0.26, r*0.22, 10, true)
	b.chrome.addTorusY(cx, vTop, cz, r*0.42, r*0.42, r*0.09, 12, 6)
}

// mcrycBuildVertical constructs a sleek white-and-gunmetal upright starship hibernation pod.
func mcrycBuildVertical(b *mcrycBuilder, w, d, h, open float64, rng *mcrycRNG) {
	baseH := h * 0.135
	capH := h * 0.125
	bodyY0 := baseH
	bodyY1 := h - capH
	bodyH := bodyY1 - bodyY0
	radX := w * 0.44
	radZ := d * 0.42

	// 1. Heavy chamfered cryogenic base housing & leveling pads
	footH := 0.028
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.rubber.addCylinder(sx*w*0.38, 0, sz*d*0.36, sx*w*0.38, footH, sz*d*0.36, w*0.065, w*0.055, 10, true)
		}
	}
	b.frame.addChamferBox(0, footH+baseH*0.42, 0, w*0.96, baseH*0.84, d*0.94, w*0.14)
	b.hull.addChamferBox(0, footH+baseH*0.82, 0, w*0.88, baseH*0.22, d*0.86, w*0.12)

	// Front entry step & frost vents
	b.frame.addBox(0, footH+baseH*0.18, d*0.46, w*0.54, baseH*0.34, d*0.12)
	for i := 0; i < 4; i++ {
		vy := footH + baseH*0.34 + float64(i)*baseH*0.11
		b.chrome.addBox(0, vy, d*0.48, w*0.40, baseH*0.03, d*0.03)
	}
	// Glowing ice-blue floor frost ring
	b.emissive.addTorusY(0, bodyY0+0.018, 0, radX*0.86, radZ*0.84, 0.016, 24, 8)

	// 2. Curved rear armored stasis shell & structural vertical pillars
	b.hull.addArcShellY(0, bodyY0, bodyY1, 0, radX, radZ, w*0.055, math.Pi*0.42, math.Pi*1.58, 16, mcrycVec3{}, 0)
	// Rear structural gunmetal spine and flank stanchions
	b.frame.addBox(0, bodyY0+bodyH*0.5, -radZ*1.02, w*0.22, bodyH*0.98, d*0.10)
	for _, sx := range []float64{-1, 1} {
		b.frame.addBox(sx*radX*0.96, bodyY0+bodyH*0.5, radZ*0.14, w*0.09, bodyH*1.02, d*0.14)
		b.accent.addBox(sx*radX*1.02, bodyY0+bodyH*0.5, radZ*0.14, w*0.03, bodyH*0.72, d*0.06)
	}
	// Interior glowing vertical stasis emitter strips
	for _, sx := range []float64{-1, 1} {
		b.emissive.addBox(sx*radX*0.78, bodyY0+bodyH*0.5, -radZ*0.18, w*0.026, bodyH*0.84, d*0.026)
	}
	// Upper halo frost emitter ring
	b.emissive.addTorusY(0, bodyY1-0.04, 0, radX*0.82, radZ*0.80, 0.016, 24, 8)

	// 3. Ergonomic contoured internal sleeper cradle (headrest, dorsal cushion, chest harness)
	cradleZ := -radZ * 0.42
	b.frame.addBox(0, bodyY0+bodyH*0.48, cradleZ-0.05, w*0.48, bodyH*0.82, 0.05)
	// Dorsal torso cushion
	b.cushion.addBox(0, bodyY0+bodyH*0.54, cradleZ+0.01, w*0.42, bodyH*0.36, 0.08)
	// Lower leg / lumbar cushion
	b.cushion.addBox(0, bodyY0+bodyH*0.24, cradleZ+0.02, w*0.38, bodyH*0.24, 0.07)
	// Contoured headrest bolster with side temple pads
	headY := bodyY0 + bodyH*0.80
	b.cushion.addBox(0, headY, cradleZ+0.02, w*0.28, bodyH*0.12, 0.08)
	for _, sx := range []float64{-1, 1} {
		b.cushion.addRotatedBox(sx*w*0.15, headY, cradleZ+0.07, w*0.06, bodyH*0.11, 0.09, 0, sx*0.32, 0)
	}
	// Angled footrest plate
	b.frame.addRotatedBox(0, bodyY0+0.07, cradleZ+0.14, w*0.40, 0.035, 0.22, 0.14, 0, 0)
	// Chest & shoulder harness straps + chrome central buckle
	for _, sx := range []float64{-1, 1} {
		b.rubber.addRotatedBox(sx*w*0.12, bodyY0+bodyH*0.64, cradleZ+0.07, w*0.045, bodyH*0.22, 0.025, 0, 0, -sx*0.16)
	}
	b.rubber.addBox(0, bodyY0+bodyH*0.52, cradleZ+0.08, w*0.36, 0.042, 0.024)
	b.chrome.addBox(0, bodyY0+bodyH*0.52, cradleZ+0.095, w*0.09, 0.065, 0.028)

	// 4. Curved translucent frosted-glass vertical canopy door (pivots open with -open)
	pivot := mcrycVec3{x: -radX * 0.96, y: bodyY0, z: radZ * 0.14}
	openAng := -open * (math.Pi * 0.56) // swings left-outward up to ~100 deg
	b.glass.addArcShellY(0, bodyY0+0.04, bodyY1-0.04, 0, radX*0.95, radZ*0.96, 0.022, -math.Pi*0.40, math.Pi*0.40, 14, pivot, openAng)
	// Door top/bottom curved frames & latch handle
	b.frame.addArcShellY(0, bodyY0, bodyY0+0.045, 0, radX*0.97, radZ*0.98, 0.038, -math.Pi*0.41, math.Pi*0.41, 12, pivot, openAng)
	b.frame.addArcShellY(0, bodyY1-0.045, bodyY1, 0, radX*0.97, radZ*0.98, 0.038, -math.Pi*0.41, math.Pi*0.41, 12, pivot, openAng)
	// Chrome vertical handle bar on right edge of glass door
	handleMid := mcrycRotateAroundY(mcrycVec3{radX * 0.86, bodyY0 + bodyH*0.52, radZ * 0.44}, pivot, openAng)
	b.chrome.addCylinder(handleMid.x, handleMid.y-bodyH*0.14, handleMid.z, handleMid.x, handleMid.y+bodyH*0.14, handleMid.z, 0.015, 0.015, 8, true)
	// Hinge knuckles
	for _, f := range []float64{0.20, 0.80} {
		hy := bodyY0 + bodyH*f
		b.chrome.addCylinder(pivot.x, hy-0.045, pivot.z, pivot.x, hy+0.045, pivot.z, 0.026, 0.026, 10, true)
	}

	// 5. Overhead coolant radiator cap
	b.hull.addChamferBox(0, bodyY1+capH*0.36, 0, w*0.90, capH*0.72, d*0.86, w*0.14)
	b.frame.addChamferBox(0, bodyY1+capH*0.82, -d*0.04, w*0.66, capH*0.30, d*0.60, w*0.09)
	// Radiator heat-exchanger fins
	for i := -3; i <= 3; i++ {
		fx := float64(i) * (w * 0.075)
		b.chrome.addBox(fx, bodyY1+capH*0.94, -d*0.04, 0.014, capH*0.24, d*0.46)
	}
	// Front status beacon bar on cap
	b.status.addBox(0, bodyY1+capH*0.46, d*0.44, w*0.32, capH*0.14, 0.026)

	// 6. Rear nitrogen canisters, coolant manifolds & ribbed cryogenic hoses
	canR := math.Min(w, d) * 0.095
	for _, sx := range []float64{-1, 1} {
		cx := sx * (radX*0.72 + canR*0.6)
		cz := -radZ * 0.88
		mcrycAddLN2Canister(b, cx, bodyY0+bodyH*0.08, bodyY0+bodyH*0.62, cz, canR)
		sag := rng.rangeF(0.02, 0.06)
		hosePts := []mcrycVec3{
			{cx, bodyY0 + bodyH*0.62 + canR*0.9, cz},
			{cx * 0.92, bodyY0 + bodyH*0.82 + sag, cz - 0.06},
			{sx * w * 0.24, bodyY1 + capH*0.45, -d * 0.36},
		}
		b.rubber.addRibbedHose(hosePts, 0.022, 8)
		lowerPts := []mcrycVec3{
			{cx, bodyY0 + bodyH*0.08, cz},
			{cx * 0.85, baseH * 0.72, cz - 0.05},
			{sx * w * 0.30, baseH * 0.55, -d * 0.42},
		}
		b.rubber.addRibbedHose(lowerPts, 0.020, 8)
	}

	// 7. Side cyan vitals column & diagnostic console (right side)
	colX := radX*1.04 + w*0.10
	colZ := radZ * 0.22
	b.frame.addBox(colX, baseH+bodyH*0.36, colZ, w*0.11, bodyH*0.72, d*0.14)
	b.emissive.addBox(colX+w*0.058, baseH+bodyH*0.34, colZ, 0.016, bodyH*0.58, d*0.05)
	mcrycAddVitalsConsole(b, colX+w*0.03, baseH+bodyH*0.64, colZ+d*0.08, w*0.26, h*0.15, 0.055, -0.32, 0.28, rng)
}

// mcrycBuildHorizontal constructs a deep-space horizontal hypersleep coffin pod on angled hydraulic legs.
func mcrycBuildHorizontal(b *mcrycBuilder, w, d, h, open float64, rng *mcrycRNG) {
	legH := h * 0.36
	tubH := h * 0.32
	lidH := h * 0.32
	tubY0 := legH
	tubY1 := legH + tubH

	// 1. Floor skid rails, rubber pads & 4 angled hydraulic legs
	for _, sz := range []float64{-1, 1} {
		b.rubber.addBox(0, 0.018, sz*d*0.40, w*0.78, 0.036, 0.085)
		b.frame.addBox(0, 0.055, sz*d*0.40, w*0.74, 0.042, 0.068)
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx, fz := sx*w*0.34, sz*d*0.39
			tx, tz := sx*w*0.28, sz*d*0.26
			b.frame.addCylinder(fx, 0.06, fz, tx, tubY0+0.04, tz, 0.042, 0.036, 10, true)
			// Secondary chrome hydraulic damper piston
			b.chrome.addCylinder(fx*0.86, 0.07, fz*0.92, tx*0.92, tubY0+0.02, tz*0.92, 0.018, 0.016, 8, true)
		}
	}

	// Under-pod central coolant manifold drum & ribbed cryogenic hoses
	b.frame.addCylinder(-w*0.24, legH*0.48, 0, w*0.24, legH*0.48, 0, legH*0.26, legH*0.26, 14, true)
	b.accent.addCylinder(-w*0.18, legH*0.48, 0, w*0.18, legH*0.48, 0, legH*0.28, legH*0.28, 14, false)
	for _, sx := range []float64{-1, 1} {
		sag := rng.rangeF(0.02, 0.05)
		hose := []mcrycVec3{
			{sx * w * 0.22, legH * 0.48, -d * 0.08},
			{sx * w * 0.34, legH*0.56 - sag, -d * 0.24},
			{sx * w * 0.38, tubY0 + tubH*0.42, -d * 0.34},
		}
		b.rubber.addRibbedHose(hose, 0.022, 8)
	}
	// Twin horizontal LN2 canisters tucked at head end (-X)
	canR := d * 0.095
	for _, sz := range []float64{-1, 1} {
		cz := sz * d * 0.22
		b.accent.addCylinder(-w*0.48, legH*0.64, cz, -w*0.26, legH*0.64, cz, canR, canR, 12, true)
		b.chrome.addCylinder(-w*0.52, legH*0.64, cz, -w*0.48, legH*0.64, cz, canR*0.35, canR*0.35, 10, true)
	}

	// 2. Elongated chamfered hypersleep coffin lower tub
	b.hull.addChamferBox(0, tubY0+tubH*0.46, 0, w*0.96, tubH*0.92, d*0.92, d*0.18)
	// Side armor bumpers & frost exhaust louvers
	for _, sz := range []float64{-1, 1} {
		b.frame.addBox(0, tubY0+tubH*0.45, sz*d*0.47, w*0.72, tubH*0.34, 0.045)
		for i := -2; i <= 2; i++ {
			b.chrome.addBox(float64(i)*w*0.12, tubY0+tubH*0.45, sz*d*0.495, w*0.07, tubH*0.18, 0.015)
		}
	}
	// Head & foot armored end caps
	b.frame.addChamferBox(-w*0.46, tubY0+tubH*0.55, 0, w*0.09, tubH*0.86, d*0.82, d*0.14)
	b.frame.addChamferBox(w*0.46, tubY0+tubH*0.55, 0, w*0.09, tubH*0.86, d*0.82, d*0.14)

	// Glowing perimeter frost-seal ring along upper lip of coffin
	b.emissive.addTorusY(0, tubY1-0.01, 0, w*0.43, d*0.41, 0.016, 28, 8)
	// Interior floor cryo light channels
	for _, sz := range []float64{-1, 1} {
		b.emissive.addBox(0, tubY0+tubH*0.80, sz*d*0.32, w*0.72, 0.018, 0.022)
	}

	// 3. Ergonomic horizontal sleeper cradle inside tub
	bedY := tubY0 + tubH*0.86
	// Torso & leg mattress
	b.cushion.addBox(w*0.04, bedY, 0, w*0.60, 0.07, d*0.56)
	// Sculpted headrest cradle (-X end)
	b.cushion.addRotatedBox(-w*0.31, bedY+0.035, 0, w*0.16, 0.08, d*0.44, 0, 0, -0.18)
	for _, sz := range []float64{-1, 1} {
		b.cushion.addBox(-w*0.32, bedY+0.075, sz*d*0.19, w*0.12, 0.065, d*0.08)
	}
	// Knee bolster & foot stop
	b.cushion.addBox(w*0.26, bedY+0.03, 0, w*0.12, 0.06, d*0.50)
	b.frame.addBox(w*0.38, bedY+0.06, 0, 0.04, 0.14, d*0.48)
	// Chest & waist restraint harness straps + chrome buckles
	for _, hx := range []float64{-w * 0.12, w * 0.08} {
		b.rubber.addBox(hx, bedY+0.045, 0, 0.055, 0.024, d*0.58)
		b.chrome.addBox(hx, bedY+0.062, 0, 0.075, 0.022, 0.075)
	}

	// 4. Curved clam-shell frosted-glass canopy lid (hinged on rear -Z lip, pivots open with -open)
	pivot := mcrycVec3{x: 0, y: tubY1, z: -d * 0.42}
	openAng := -open * (math.Pi * 0.38) // pivots up toward -Z up to ~68 deg
	lidRZ := d * 0.42
	b.glass.addArcShellX(-w*0.40, w*0.40, tubY1, 0, lidH*0.95, lidRZ, 0.024, -math.Pi*0.44, math.Pi*0.44, 14, pivot, openAng)
	// Arched canopy ribs & end frames
	for _, rx := range []float64{-w * 0.41, -w * 0.14, w * 0.14, w * 0.41} {
		b.frame.addArcShellX(rx-0.025, rx+0.025, tubY1, 0, lidH*0.99, lidRZ*1.02, 0.036, -math.Pi*0.46, math.Pi*0.46, 12, pivot, openAng)
	}
	// Front longitudinal handle bar on lid lip
	h0 := mcrycRotateAroundX(mcrycVec3{-w * 0.18, tubY1 + 0.06, lidRZ * 1.04}, pivot, openAng)
	h1 := mcrycRotateAroundX(mcrycVec3{w * 0.18, tubY1 + 0.06, lidRZ * 1.04}, pivot, openAng)
	b.chrome.addCylinder(h0.x, h0.y, h0.z, h1.x, h1.y, h1.z, 0.016, 0.016, 8, true)

	// Rear hinge knuckles & lid-lifting hydraulic struts
	for _, sx := range []float64{-1, 1} {
		b.chrome.addCylinder(sx*w*0.30-0.04, pivot.y, pivot.z, sx*w*0.30+0.04, pivot.y, pivot.z, 0.024, 0.024, 10, true)
		if open > 0.01 {
			basePt := mcrycVec3{sx * w * 0.36, tubY1 - 0.02, -d * 0.12}
			lidPt := mcrycRotateAroundX(mcrycVec3{sx * w * 0.36, tubY1 + 0.04, d * 0.12}, pivot, openAng)
			b.chrome.addCylinder(basePt.x, basePt.y, basePt.z, lidPt.x, lidPt.y, lidPt.z, 0.015, 0.013, 8, true)
		}
	}

	// 5. Side diagnostic vitals monitor console on cantilevered arm (front-left)
	armBase := mcrycVec3{-w * 0.28, tubY0 + tubH*0.52, d * 0.46}
	armTip := mcrycVec3{-w * 0.34, tubY1 + 0.14, d * 0.62}
	b.chrome.addCylinder(armBase.x, armBase.y, armBase.z, armTip.x, armTip.y, armTip.z, 0.024, 0.020, 10, true)
	mcrycAddVitalsConsole(b, armTip.x, armTip.y+0.04, armTip.z+0.03, w*0.18, h*0.24, 0.05, -0.45, 0.18, rng)
}

// mcrycBuildIndustrial constructs a rugged dark-steel hazard-striped bio-containment cryo-vault.
func mcrycBuildIndustrial(b *mcrycBuilder, w, d, h, open float64, rng *mcrycRNG) {
	baseH := h * 0.14
	capH := h * 0.15
	bodyY0 := baseH
	bodyY1 := h - capH
	bodyH := bodyY1 - bodyY0
	vaultR := math.Min(w*0.30, d*0.38)

	// 1. Heavy bolted dark-steel base vault with hazard-striped bumper skirt
	b.frame.addChamferBox(0, baseH*0.46, 0, w*0.98, baseH*0.92, d*0.94, w*0.09)
	b.hull.addChamferBox(0, baseH*0.86, 0, w*0.90, baseH*0.26, d*0.86, w*0.08)
	// Hazard warning stripes along front base skirt
	stripes := 7
	for i := 0; i < stripes; i++ {
		tx := (float64(i)/float64(stripes-1) - 0.5) * w * 0.72
		if i%2 == 0 {
			b.accent.addRotatedBox(tx, baseH*0.36, d*0.475, w*0.065, baseH*0.36, 0.022, 0, 0, 0.38)
		} else {
			b.rubber.addRotatedBox(tx, baseH*0.36, d*0.475, w*0.065, baseH*0.36, 0.022, 0, 0, 0.38)
		}
	}
	// Corner anchor bolts
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.chrome.addCylinder(sx*w*0.44, baseH*0.92, sz*d*0.42, sx*w*0.44, baseH*1.04, sz*d*0.42, 0.024, 0.024, 8, true)
		}
	}

	// 2. Armored bio-containment cryo-vault chamber with bolted flange rings
	b.hull.addArcShellY(0, bodyY0, bodyY1, 0, vaultR, vaultR, 0.065, math.Pi*0.36, math.Pi*1.64, 16, mcrycVec3{}, 0)
	// Heavy top & bottom bolted flange collars
	b.frame.addTorusY(0, bodyY0+0.04, 0, vaultR*1.03, vaultR*1.03, 0.048, 20, 8)
	b.frame.addTorusY(0, bodyY1-0.04, 0, vaultR*1.03, vaultR*1.03, 0.048, 20, 8)
	for i := 0; i < 12; i++ {
		ang := float64(i) / 12.0 * 2.0 * math.Pi
		bx, bz := math.Sin(ang)*vaultR*1.06, math.Cos(ang)*vaultR*1.06
		b.chrome.addCylinder(bx, bodyY0+0.02, bz, bx, bodyY0+0.10, bz, 0.016, 0.016, 6, true)
		b.chrome.addCylinder(bx, bodyY1-0.10, bz, bx, bodyY1-0.02, bz, 0.016, 0.016, 6, true)
	}
	// Vertical steel I-beam stanchions flanking vault
	for _, sx := range []float64{-1, 1} {
		b.frame.addBox(sx*vaultR*1.04, bodyY0+bodyH*0.5, vaultR*0.18, 0.095, bodyH*1.02, 0.13)
		b.accent.addBox(sx*vaultR*1.09, bodyY0+bodyH*0.16, vaultR*0.18, 0.024, bodyH*0.12, 0.08)
		b.accent.addBox(sx*vaultR*1.09, bodyY0+bodyH*0.84, vaultR*0.18, 0.024, bodyH*0.12, 0.08)
	}
	// Interior glowing cryo core rings & vertical emitter bars
	b.emissive.addTorusY(0, bodyY0+0.08, 0, vaultR*0.78, vaultR*0.78, 0.018, 20, 8)
	b.emissive.addTorusY(0, bodyY1-0.08, 0, vaultR*0.78, vaultR*0.78, 0.018, 20, 8)
	for _, sx := range []float64{-1, 1} {
		b.emissive.addBox(sx*vaultR*0.70, bodyY0+bodyH*0.5, -vaultR*0.26, 0.026, bodyH*0.80, 0.026)
	}

	// 3. Internal rugged bio-preservation cradle & harness
	cz := -vaultR * 0.38
	b.frame.addBox(0, bodyY0+bodyH*0.48, cz-0.05, vaultR*0.92, bodyH*0.80, 0.06)
	b.cushion.addBox(0, bodyY0+bodyH*0.56, cz+0.02, vaultR*0.82, bodyH*0.36, 0.08)
	b.cushion.addBox(0, bodyY0+bodyH*0.24, cz+0.02, vaultR*0.74, bodyH*0.24, 0.07)
	b.cushion.addBox(0, bodyY0+bodyH*0.80, cz+0.02, vaultR*0.56, bodyH*0.12, 0.08)
	b.rubber.addBox(0, bodyY0+bodyH*0.54, cz+0.09, vaultR*0.76, 0.055, 0.028)
	b.chrome.addBox(0, bodyY0+bodyH*0.54, cz+0.11, 0.10, 0.075, 0.032)

	// 4. Heavy curved frosted sight-glass hatch with bolted clamp latches (pivots with -open)
	pivot := mcrycVec3{x: -vaultR * 1.02, y: bodyY0, z: vaultR * 0.18}
	openAng := -open * (math.Pi * 0.52)
	b.glass.addArcShellY(0, bodyY0+0.08, bodyY1-0.08, 0, vaultR*0.94, vaultR*0.94, 0.030, -math.Pi*0.34, math.Pi*0.34, 14, pivot, openAng)
	b.frame.addArcShellY(0, bodyY0+0.02, bodyY0+0.09, 0, vaultR*0.98, vaultR*0.98, 0.048, -math.Pi*0.36, math.Pi*0.36, 12, pivot, openAng)
	b.frame.addArcShellY(0, bodyY1-0.09, bodyY1-0.02, 0, vaultR*0.98, vaultR*0.98, 0.048, -math.Pi*0.36, math.Pi*0.36, 12, pivot, openAng)
	// Heavy bolted clamp latches along right rim of hatch
	latchTwist := open * 0.9
	for _, f := range []float64{0.22, 0.42, 0.62, 0.80} {
		ly := bodyY0 + bodyH*f
		lp := mcrycRotateAroundY(mcrycVec3{vaultR * 0.86, ly, vaultR * 0.44}, pivot, openAng)
		b.chrome.addBox(lp.x, lp.y, lp.z, 0.055, 0.055, 0.055)
		b.accent.addRotatedBox(lp.x+0.035, lp.y, lp.z+0.02, 0.09, 0.024, 0.024, 0, openAng, latchTwist)
	}
	// Heavy forged double-knuckle hinges
	for _, f := range []float64{0.18, 0.50, 0.82} {
		hy := bodyY0 + bodyH*f
		b.chrome.addCylinder(pivot.x, hy-0.05, pivot.z, pivot.x, hy+0.05, pivot.z, 0.032, 0.032, 10, true)
	}

	// 5. Twin pressurized LN2 side tanks with pressure gauges & ribbed cryo hoses
	tankR := w * 0.115
	for _, sx := range []float64{-1, 1} {
		tx := sx * (vaultR + tankR*1.12)
		tz := -d * 0.04
		mcrycAddLN2Canister(b, tx, bodyY0+0.04, bodyY0+bodyH*0.76, tz, tankR)

		// Analog pressure gauge mounted on front of each LN2 tank
		gy := bodyY0 + bodyH*0.58
		gz := tz + tankR*1.04
		b.chrome.addCylinder(tx, gy, gz-0.02, tx, gy, gz+0.025, 0.052, 0.052, 12, true)
		b.emissive.addCylinder(tx, gy, gz+0.024, tx, gy, gz+0.030, 0.042, 0.042, 12, true)
		needleAng := rng.rangeF(-1.1, 1.1)
		b.frame.addRotatedBox(tx, gy, gz+0.035, 0.008, 0.036, 0.008, 0, 0, needleAng)

		// Upper & lower ribbed flexible cryogenic hoses into vault manifold
		sag := rng.rangeF(0.02, 0.05)
		upHose := []mcrycVec3{
			{tx, bodyY0 + bodyH*0.76 + tankR*0.95, tz},
			{tx * 0.86, bodyY1 + capH*0.25 + sag, tz - 0.04},
			{sx * vaultR * 0.62, bodyY1 + capH*0.35, -vaultR * 0.20},
		}
		b.rubber.addRibbedHose(upHose, 0.026, 8)
		loHose := []mcrycVec3{
			{tx, bodyY0 + 0.12, tz + tankR*0.4},
			{tx * 0.80, baseH * 0.72, tz + tankR*0.6},
			{sx * vaultR * 0.72, baseH * 0.62, vaultR * 0.25},
		}
		b.rubber.addRibbedHose(loHose, 0.024, 8)
	}

	// 6. Overhead industrial chiller unit, exhaust stacks & amber warning beacons
	b.hull.addChamferBox(0, bodyY1+capH*0.44, 0, w*0.74, capH*0.84, d*0.76, w*0.08)
	b.frame.addBox(0, bodyY1+capH*0.44, d*0.39, w*0.48, capH*0.50, 0.03)
	for _, sx := range []float64{-1, 1} {
		// Exhaust stack
		b.frame.addCylinder(sx*w*0.22, bodyY1+capH*0.84, -d*0.18, sx*w*0.22, bodyY1+capH*1.04, -d*0.18, 0.052, 0.048, 10, true)
		// Amber warning beacon
		b.status.addCylinder(sx*w*0.28, bodyY1+capH*0.84, d*0.20, sx*w*0.28, bodyY1+capH*0.98, d*0.20, 0.036, 0.032, 10, true)
	}

	// 7. Ruggedized side vitals & pressure console (right front stanchion)
	conX := vaultR*1.05 + tankR*0.35
	conZ := vaultR * 0.72
	b.frame.addBox(conX, baseH+bodyH*0.28, conZ, 0.07, bodyH*0.56, 0.07)
	mcrycAddVitalsConsole(b, conX, baseH+bodyH*0.56, conZ+0.04, w*0.22, h*0.14, 0.065, -0.35, 0.22, rng)
}

func mcrycMaterials(style string, lit bool) (hull, frame, chrome, glass, cushion, rubber, accent, emissive, status scenemodel.Material) {
	hullColor := math3d.Vec4{X: 0.84, Y: 0.87, Z: 0.90, W: 1.0}
	hullRough, hullMetal := float32(0.34), float32(0.18)
	frameColor := math3d.Vec4{X: 0.20, Y: 0.23, Z: 0.27, W: 1.0}
	frameRough, frameMetal := float32(0.44), float32(0.78)
	glassColor := math3d.Vec4{X: 0.62, Y: 0.88, Z: 0.98, W: 0.36}
	glassRough := float32(0.18)
	cushionColor := math3d.Vec4{X: 0.14, Y: 0.17, Z: 0.22, W: 1.0}
	accentColor := math3d.Vec4{X: 0.16, Y: 0.44, Z: 0.64, W: 1.0}
	accentRough, accentMetal := float32(0.38), float32(0.42)
	statusColor := math3d.Vec4{X: 0.36, Y: 0.96, Z: 0.64, W: 1.0}
	statusEm := math3d.Vec3{X: 0.18, Y: 1.65, Z: 0.72}

	switch style {
	case "horizontal":
		hullColor = math3d.Vec4{X: 0.76, Y: 0.80, Z: 0.84, W: 1.0}
		hullRough, hullMetal = 0.38, 0.28
		frameColor = math3d.Vec4{X: 0.17, Y: 0.20, Z: 0.24, W: 1.0}
		frameRough, frameMetal = 0.48, 0.74
		glassColor = math3d.Vec4{X: 0.58, Y: 0.86, Z: 0.97, W: 0.38}
		glassRough = 0.20
		cushionColor = math3d.Vec4{X: 0.13, Y: 0.18, Z: 0.26, W: 1.0}
		accentColor = math3d.Vec4{X: 0.14, Y: 0.46, Z: 0.56, W: 1.0}
		accentRough, accentMetal = 0.42, 0.36
	case "industrial":
		hullColor = math3d.Vec4{X: 0.26, Y: 0.29, Z: 0.32, W: 1.0}
		hullRough, hullMetal = 0.56, 0.72
		frameColor = math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.18, W: 1.0}
		frameRough, frameMetal = 0.62, 0.80
		glassColor = math3d.Vec4{X: 0.54, Y: 0.84, Z: 0.86, W: 0.44}
		glassRough = 0.26
		cushionColor = math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.14, W: 1.0}
		accentColor = math3d.Vec4{X: 0.86, Y: 0.64, Z: 0.10, W: 1.0}
		accentRough, accentMetal = 0.52, 0.18
		statusColor = math3d.Vec4{X: 0.98, Y: 0.64, Z: 0.18, W: 1.0}
		statusEm = math3d.Vec3{X: 1.95, Y: 0.92, Z: 0.14}
	}

	emColor := math3d.Vec4{X: 0.58, Y: 0.92, Z: 1.0, W: 1.0}
	emGlow := math3d.Vec3{X: 0.28, Y: 1.45, Z: 2.25}
	emRough := float32(0.18)
	if !lit {
		emColor = math3d.Vec4{X: 0.16, Y: 0.26, Z: 0.32, W: 1.0}
		emGlow = math3d.Vec3{}
		emRough = 0.32
		statusColor = math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.22, W: 1.0}
		statusEm = math3d.Vec3{}
	}

	hull = scenemodel.Material{
		Name:      "cryo_hull",
		BaseColor: hullColor,
		Roughness: hullRough,
		Metallic:  hullMetal,
	}
	frame = scenemodel.Material{
		Name:      "cryo_frame",
		BaseColor: frameColor,
		Roughness: frameRough,
		Metallic:  frameMetal,
	}
	chrome = scenemodel.Material{
		Name:      "cryo_chrome",
		BaseColor: math3d.Vec4{X: 0.78, Y: 0.82, Z: 0.86, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.92,
	}
	glass = scenemodel.Material{
		Name:        "cryo_glass",
		BaseColor:   glassColor,
		Roughness:   glassRough,
		Metallic:    0.06,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}
	cushion = scenemodel.Material{
		Name:      "cryo_cushion",
		BaseColor: cushionColor,
		Roughness: 0.76,
		Metallic:  0.04,
	}
	rubber = scenemodel.Material{
		Name:      "cryo_rubber",
		BaseColor: math3d.Vec4{X: 0.08, Y: 0.09, Z: 0.11, W: 1.0},
		Roughness: 0.84,
		Metallic:  0.04,
	}
	accent = scenemodel.Material{
		Name:      "cryo_accent",
		BaseColor: accentColor,
		Roughness: accentRough,
		Metallic:  accentMetal,
	}
	emissive = scenemodel.Material{
		Name:      "cryo_emissive",
		BaseColor: emColor,
		Roughness: emRough,
		Metallic:  0.05,
		Emissive:  emGlow,
	}
	status = scenemodel.Material{
		Name:      "cryo_status",
		BaseColor: statusColor,
		Roughness: 0.24,
		Metallic:  0.08,
		Emissive:  statusEm,
	}
	return
}

func mcrycBuild(opts mcrycOptions) (*scenemodel.Built, mcrycReport, error) {
	if !mcrycValidStyle(opts.Style) {
		return nil, mcrycReport{}, fmt.Errorf("gen mesh cryochamber: unsupported style %q", opts.Style)
	}
	w, d, h := mcrycResolveDims(opts)
	rng := mcrycNewRNG(opts.Seed)

	var b mcrycBuilder
	switch opts.Style {
	case "vertical":
		mcrycBuildVertical(&b, w, d, h, opts.Open, rng)
	case "horizontal":
		mcrycBuildHorizontal(&b, w, d, h, opts.Open, rng)
	case "industrial":
		mcrycBuildIndustrial(&b, w, d, h, opts.Open, rng)
	}
	b.groundToZero()

	hullMat, frameMat, chromeMat, glassMat, cushionMat, rubberMat, accentMat, emissiveMat, statusMat := mcrycMaterials(opts.Style, opts.Lit)

	type mcrycSlot struct {
		sub *mcrycSubmesh
		mat scenemodel.Material
	}
	slots := []mcrycSlot{
		{sub: &b.hull, mat: hullMat},
		{sub: &b.frame, mat: frameMat},
		{sub: &b.chrome, mat: chromeMat},
		{sub: &b.glass, mat: glassMat},
		{sub: &b.cushion, mat: cushionMat},
		{sub: &b.rubber, mat: rubberMat},
		{sub: &b.accent, mat: accentMat},
		{sub: &b.emissive, mat: emissiveMat},
		{sub: &b.status, mat: statusMat},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		if sl.mat.Emissive.X > 0 || sl.mat.Emissive.Y > 0 || sl.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			},
			MeshID:     matID,
			MaterialID: matID,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	nodeName := "cryochamber_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mcrycReport{}, fmt.Errorf("gen mesh cryochamber: build scene graph: %w", err)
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

	rep := mcrycReport{
		Style:       opts.Style,
		Width:       w,
		Depth:       d,
		Height:      h,
		Open:        opts.Open,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		HasEmissive: hasEmissive,
		Materials:   matNames,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mcrycCleanVec3(bMin),
		BoundsMax:   mcrycCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcrycWriteGLB(outPath string, opts mcrycOptions) (mcrycReport, error) {
	built, rep, err := mcrycBuild(opts)
	if err != nil {
		return mcrycReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcrycReport{}, fmt.Errorf("gen mesh cryochamber: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mcrycReport{}, fmt.Errorf("gen mesh cryochamber: mkdir: %w", err)
	}
	if err := mcrycWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcrycReport{}, fmt.Errorf("gen mesh cryochamber: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mcrycWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshcryochamber-*.tmp")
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
