package meshcon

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
	mcnsdDefaultStyle  = "bridge"
	mcnsdDefaultWidth  = 2.4
	mcnsdDefaultDepth  = 1.05
	mcnsdDefaultHeight = 1.38
	mcnsdDefaultLit    = true
	mcnsdDefaultSeed   = int64(1)
)

// mcnsdCommand builds the bridge-desk, bunker and security styles of kiln gen mesh console, the models kiln gen mesh consoledesk made before it was merged into console.
var mcnsdCommand = &clikit.Command{
	Name:   "meshconsole",
	Define: mcnsdDefine,
}

type mcnsdOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mcnsdReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"has_emissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"bounds_min"`
	BoundsMax   [3]float64 `json:"bounds_max"`
}

type mcnsdResult struct {
	clikit.Result
	mcnsdReport
}

func mcnsdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcnsdDefaultStyle, "console desk `style`: bridge, bunker, or security")
	fs.Float64Var(&width, "width", mcnsdDefaultWidth, "overall console desk `width` along X in meters (> 0)")
	fs.Float64Var(&depth, "depth", mcnsdDefaultDepth, "overall console desk `depth` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", mcnsdDefaultHeight, "overall console desk `height` along Y in meters (> 0)")
	fs.BoolVar(&lit, "lit", mcnsdDefaultLit, "include emissive glowing telemetry screens, illuminated tactical buttons, and warning lamps")
	fs.Int64Var(&seed, "seed", mcnsdDefaultSeed, "deterministic PRNG `seed` for subtle structural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh console takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh console needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "bridge", "bunker", "security":
		default:
			return clikit.Usagef("-style must be bridge, bunker, or security, got %q", style)
		}

		if !mcnsdIsFinite(width) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if !mcnsdIsFinite(depth) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if !mcnsdIsFinite(height) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := mcnsdOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mcnsdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcnsdResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshconsole"},
			mcnsdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcnsdIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// mcnsdRNG is a deterministic xorshift64* PRNG for repeatable procedural variation.
type mcnsdRNG struct {
	state uint64
}

func mcnsdNewRNG(seed int64) *mcnsdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mcnsdRNG{state: s}
}

func (r *mcnsdRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mcnsdRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mcnsdRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mcnsdVec3 struct {
	x, y, z float64
}

func mcnsdNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mcnsdTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mcnsdNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func mcnsdCleanVec3(v [3]float64) [3]float64 {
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

func mcnsdRotateXYZ(v mcnsdVec3, rx, ry, rz float64) mcnsdVec3 {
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

// mcnsdSubmesh accumulates indexed triangles with unit normals and UVs.
type mcnsdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcnsdSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcnsdNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcnsdSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcnsdSubmesh) addQuad(a, b, c, d mcnsdVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mcnsdTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.addVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mcnsdSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mcnsdSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	xf := func(x, y, z float64) mcnsdVec3 {
		p := mcnsdRotateXYZ(mcnsdVec3{x, y, z}, rx, ry, rz)
		return mcnsdVec3{cx + p.x, cy + p.y, cz + p.z}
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

// addTaperedBox appends a vertical frustum box with independent bottom/top footprint and optional Z shear.
func (m *mcnsdSubmesh) addTaperedBox(cx, baseY, cz, botW, topW, botD, topD, height, topZShift, ry float64) {
	if height <= 1e-7 || botW <= 1e-7 || topW <= 1e-7 || botD <= 1e-7 || topD <= 1e-7 {
		return
	}
	hbw, htw := botW*0.5, topW*0.5
	hbd, htd := botD*0.5, topD*0.5
	xf := func(x, y, z float64) mcnsdVec3 {
		p := mcnsdRotateXYZ(mcnsdVec3{x, y, z}, 0, ry, 0)
		return mcnsdVec3{cx + p.x, baseY + p.y, cz + p.z}
	}

	p000 := xf(-hbw, 0, -hbd)
	p100 := xf(hbw, 0, -hbd)
	p101 := xf(hbw, 0, hbd)
	p001 := xf(-hbw, 0, hbd)

	p010 := xf(-htw, height, -htd+topZShift)
	p110 := xf(htw, height, -htd+topZShift)
	p111 := xf(htw, height, htd+topZShift)
	p011 := xf(-htw, height, htd+topZShift)

	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +Z front
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -Z back
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +X right
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -X left
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +Y top
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -Y bottom
}

// addCylinder appends a tapered cylinder along the segment from p0 to p1.
func (m *mcnsdSubmesh) addCylinder(x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, capped bool) {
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
	ux, uy, uz := mcnsdNormalize3(
		refY*az-refZ*ay,
		refZ*ax-refX*az,
		refX*ay-refY*ax,
	)
	vx, vy, vz := mcnsdNormalize3(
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
		nx, ny, nz := mcnsdNormalize3(rx+ax*slope, ry+ay*slope, rz+az*slope)

		m.addVertex(x0+rx*r0, y0+ry*r0, z0+rz*r0, nx, ny, nz, t, 0)
		m.addVertex(x1+rx*r1, y1+ry*r1, z1+rz*r1, nx, ny, nz, t, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addTri(i0, i2, i3)
		m.addTri(i0, i3, i1)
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

// addHollowRing appends a hollow cylindrical bezel/ring along the segment from p0 to p1.
func (m *mcnsdSubmesh) addHollowRing(x0, y0, z0, x1, y1, z1, outerR, innerR float64, segs int) {
	if segs < 8 || outerR <= innerR+1e-6 {
		return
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
	ux, uy, uz := mcnsdNormalize3(
		refY*az-refZ*ay,
		refZ*ax-refX*az,
		refX*ay-refY*ax,
	)
	vx, vy, vz := mcnsdNormalize3(
		ay*uz-az*uy,
		az*ux-ax*uz,
		ax*uy-ay*ux,
	)

	// Outer wall
	outerBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx, ry, rz := ux*ca+vx*sa, uy*ca+vy*sa, uz*ca+vz*sa
		m.addVertex(x0+rx*outerR, y0+ry*outerR, z0+rz*outerR, rx, ry, rz, t, 0)
		m.addVertex(x1+rx*outerR, y1+ry*outerR, z1+rz*outerR, rx, ry, rz, t, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := outerBase + uint32(i*2)
		m.addTri(i0, i0+2, i0+3)
		m.addTri(i0, i0+3, i0+1)
	}

	// Inner wall
	innerBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx, ry, rz := ux*ca+vx*sa, uy*ca+vy*sa, uz*ca+vz*sa
		m.addVertex(x0+rx*innerR, y0+ry*innerR, z0+rz*innerR, -rx, -ry, -rz, t, 0)
		m.addVertex(x1+rx*innerR, y1+ry*innerR, z1+rz*innerR, -rx, -ry, -rz, t, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := innerBase + uint32(i*2)
		m.addTri(i0, i0+3, i0+2)
		m.addTri(i0, i0+1, i0+3)
	}

	// Front and back annular rims
	for _, end := range []struct {
		px, py, pz float64
		nx, ny, nz float64
		flip       bool
	}{
		{x0, y0, z0, -ax, -ay, -az, true},
		{x1, y1, z1, ax, ay, az, false},
	} {
		rimBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx, ry, rz := ux*ca+vx*sa, uy*ca+vy*sa, uz*ca+vz*sa
			m.addVertex(end.px+rx*innerR, end.py+ry*innerR, end.pz+rz*innerR, end.nx, end.ny, end.nz, t, 0)
			m.addVertex(end.px+rx*outerR, end.py+ry*outerR, end.pz+rz*outerR, end.nx, end.ny, end.nz, t, 1)
		}
		for i := 0; i < segs; i++ {
			i0 := rimBase + uint32(i*2)
			if end.flip {
				m.addTri(i0, i0+2, i0+3)
				m.addTri(i0, i0+3, i0+1)
			} else {
				m.addTri(i0, i0+3, i0+2)
				m.addTri(i0, i0+1, i0+3)
			}
		}
	}
}

// addSphere appends an ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (m *mcnsdSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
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
			m.addVertex(cx+nx*rx, cy+ny*ry, cz+nz*rz, nx/rx, ny/ry, nz/rz, u, v)
		}
	}
	stride := uint32(lonSegs + 1)
	for j := 0; j < latSegs; j++ {
		for i := 0; i < lonSegs; i++ {
			i0 := baseIdx + uint32(j)*stride + uint32(i)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			m.addTri(i0, i1, i2)
			m.addTri(i1, i3, i2)
		}
	}
}

// addTorusArc appends a tubular arc in the local XY plane rotated by (rx, ry, rz) and centered at (cx, cy, cz).
func (m *mcnsdSubmesh) addTorusArc(cx, cy, cz, majorR, minorR, startAng, endAng float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 4 {
		majorSegs = 4
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	baseIdx := uint32(len(m.positions))
	for j := 0; j <= majorSegs; j++ {
		v := float64(j) / float64(majorSegs)
		theta := startAng + (endAng-startAng)*v
		ct, st := math.Cos(theta), math.Sin(theta)
		for i := 0; i <= minorSegs; i++ {
			u := float64(i) / float64(minorSegs)
			phi := u * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			lx := (majorR + minorR*cp) * ct
			ly := (majorR + minorR*cp) * st
			lz := minorR * sp
			lnx := cp * ct
			lny := cp * st
			lnz := sp
			p := mcnsdRotateXYZ(mcnsdVec3{lx, ly, lz}, rx, ry, rz)
			n := mcnsdRotateXYZ(mcnsdVec3{lnx, lny, lnz}, rx, ry, rz)
			m.addVertex(cx+p.x, cy+p.y, cz+p.z, n.x, n.y, n.z, u, v)
		}
	}
	stride := uint32(minorSegs + 1)
	for j := 0; j < majorSegs; j++ {
		for i := 0; i < minorSegs; i++ {
			i0 := baseIdx + uint32(j)*stride + uint32(i)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			m.addTri(i0, i2, i1)
			m.addTri(i1, i2, i3)
		}
	}
}

type mcnsdBuilder struct {
	chassis       mcnsdSubmesh
	darkMetal     mcnsdSubmesh
	chrome        mcnsdSubmesh
	deck          mcnsdSubmesh
	screenPrimary mcnsdSubmesh
	screenAccent  mcnsdSubmesh
	detail        mcnsdSubmesh
	glass         mcnsdSubmesh
}

func (b *mcnsdBuilder) allSubmeshes() []*mcnsdSubmesh {
	return []*mcnsdSubmesh{
		&b.chassis,
		&b.darkMetal,
		&b.chrome,
		&b.deck,
		&b.screenPrimary,
		&b.screenAccent,
		&b.detail,
		&b.glass,
	}
}

type mcnsdPalette struct {
	chassisColor       math3d.Vec4
	chassisRough       float32
	chassisMetal       float32
	darkColor          math3d.Vec4
	darkRough          float32
	darkMetal          float32
	chromeColor        math3d.Vec4
	chromeRough        float32
	chromeMetal        float32
	deckColor          math3d.Vec4
	deckRough          float32
	deckMetal          float32
	screenPrimaryColor math3d.Vec4
	screenPrimaryEmiss math3d.Vec3
	screenAccentColor  math3d.Vec4
	screenAccentEmiss  math3d.Vec3
	detailColor        math3d.Vec4
	detailRough        float32
	detailMetal        float32
	glassColor         math3d.Vec4
}

func mcnsdResolvePalette(style string, lit bool) mcnsdPalette {
	switch style {
	case "bunker":
		p := mcnsdPalette{
			chassisColor:       math3d.Vec4{X: 0.34, Y: 0.42, Z: 0.35, W: 1}, // Cold-War sage-green steel
			chassisRough:       0.58,
			chassisMetal:       0.42,
			darkColor:          math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.15, W: 1}, // dark gunmetal steel
			darkRough:          0.52,
			darkMetal:          0.62,
			chromeColor:        math3d.Vec4{X: 0.76, Y: 0.73, Z: 0.62, W: 1}, // aged brass/steel hardware
			chromeRough:        0.30,
			chromeMetal:        0.82,
			deckColor:          math3d.Vec4{X: 0.19, Y: 0.21, Z: 0.20, W: 1}, // matte olive-charcoal panel
			deckRough:          0.62,
			deckMetal:          0.35,
			screenPrimaryColor: math3d.Vec4{X: 0.08, Y: 0.22, Z: 0.11, W: 1}, // phosphor green CRT
			screenAccentColor:  math3d.Vec4{X: 0.45, Y: 0.26, Z: 0.08, W: 1}, // amber/red warning lamp
			detailColor:        math3d.Vec4{X: 0.78, Y: 0.12, Z: 0.10, W: 1}, // chunky red launch button
			detailRough:        0.36,
			detailMetal:        0.10,
			glassColor:         math3d.Vec4{X: 0.16, Y: 0.24, Z: 0.18, W: 1},
		}
		if lit {
			p.screenPrimaryColor = math3d.Vec4{X: 0.16, Y: 0.72, Z: 0.28, W: 1}
			p.screenPrimaryEmiss = math3d.Vec3{X: 0.14, Y: 0.92, Z: 0.28}
			p.screenAccentColor = math3d.Vec4{X: 0.96, Y: 0.42, Z: 0.10, W: 1}
			p.screenAccentEmiss = math3d.Vec3{X: 1.15, Y: 0.44, Z: 0.08}
		}
		return p

	case "security":
		p := mcnsdPalette{
			chassisColor:       math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.23, W: 1}, // sleek dark steel
			chassisRough:       0.40,
			chassisMetal:       0.64,
			darkColor:          math3d.Vec4{X: 0.09, Y: 0.10, Z: 0.12, W: 1}, // matte black monitor/rack bezel
			darkRough:          0.42,
			darkMetal:          0.48,
			chromeColor:        math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.84, W: 1}, // brushed aluminum poles & mic
			chromeRough:        0.24,
			chromeMetal:        0.88,
			deckColor:          math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.29, W: 1}, // dark laminate desktop
			deckRough:          0.52,
			deckMetal:          0.16,
			screenPrimaryColor: math3d.Vec4{X: 0.07, Y: 0.10, Z: 0.14, W: 1}, // CCTV monitor off-glass
			screenAccentColor:  math3d.Vec4{X: 0.24, Y: 0.14, Z: 0.10, W: 1}, // status LEDs off
			detailColor:        math3d.Vec4{X: 0.88, Y: 0.84, Z: 0.76, W: 1}, // ceramic coffee mug & warm trim
			detailRough:        0.26,
			detailMetal:        0.04,
			glassColor:         math3d.Vec4{X: 0.12, Y: 0.16, Z: 0.22, W: 1},
		}
		if lit {
			p.screenPrimaryColor = math3d.Vec4{X: 0.28, Y: 0.52, Z: 0.68, W: 1}
			p.screenPrimaryEmiss = math3d.Vec3{X: 0.26, Y: 0.56, Z: 0.78}
			p.screenAccentColor = math3d.Vec4{X: 0.94, Y: 0.26, Z: 0.18, W: 1}
			p.screenAccentEmiss = math3d.Vec3{X: 0.95, Y: 0.22, Z: 0.12}
		}
		return p

	default: // "bridge"
		p := mcnsdPalette{
			chassisColor:       math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.93, W: 1}, // satin white starship composite
			chassisRough:       0.28,
			chassisMetal:       0.22,
			darkColor:          math3d.Vec4{X: 0.16, Y: 0.19, Z: 0.24, W: 1}, // gunmetal structural ribs
			darkRough:          0.38,
			darkMetal:          0.74,
			chromeColor:        math3d.Vec4{X: 0.80, Y: 0.84, Z: 0.88, W: 1}, // anodized titanium accents
			chromeRough:        0.20,
			chromeMetal:        0.90,
			deckColor:          math3d.Vec4{X: 0.11, Y: 0.14, Z: 0.19, W: 1}, // gloss-matte tactical touch surface
			deckRough:          0.30,
			deckMetal:          0.34,
			screenPrimaryColor: math3d.Vec4{X: 0.08, Y: 0.20, Z: 0.26, W: 1}, // holo screen glass (dim)
			screenAccentColor:  math3d.Vec4{X: 0.24, Y: 0.18, Z: 0.10, W: 1}, // touch keys (dim)
			detailColor:        math3d.Vec4{X: 0.22, Y: 0.28, Z: 0.36, W: 1}, // flight yoke grip pads
			detailRough:        0.48,
			detailMetal:        0.25,
			glassColor:         math3d.Vec4{X: 0.32, Y: 0.78, Z: 0.92, W: 0.42},
		}
		if lit {
			p.screenPrimaryColor = math3d.Vec4{X: 0.22, Y: 0.88, Z: 0.98, W: 0.78}
			p.screenPrimaryEmiss = math3d.Vec3{X: 0.18, Y: 0.95, Z: 1.18}
			p.screenAccentColor = math3d.Vec4{X: 0.98, Y: 0.68, Z: 0.22, W: 1}
			p.screenAccentEmiss = math3d.Vec3{X: 1.05, Y: 0.62, Z: 0.14}
		}
		return p
	}
}

// mcnsdBuildBridge constructs a sweeping wrap-around white-and-gunmetal starship bridge console
// with translucent floating cyan holo-screens, backlit touch-key banks, and an ergonomic flight yoke.
func mcnsdBuildBridge(b *mcnsdBuilder, rng *mcnsdRNG) {
	// Wing geometry: center module + angled left/right wings wrapping toward +Z (operator side).
	wingAngle := 0.42 + rng.rangeF(-0.03, 0.03) // ~24 deg wrap-around

	// Helper to place geometry in a wing's local coordinate frame rotated around Y at pivot (px, pz).
	addWingBox := func(sub *mcnsdSubmesh, px, pz, yaw, lx, ly, lz, sx, sy, sz, rx float64) {
		c, s := math.Cos(yaw), math.Sin(yaw)
		wx := px + lx*c + lz*s
		wz := pz - lx*s + lz*c
		sub.addRotatedBox(wx, ly, wz, sx, sy, sz, rx, yaw, 0)
	}

	// Base floor plinths and knee-well recess (left & right swept support pedestals).
	for _, side := range []float64{-1, 1} {
		px := side * 0.82
		pz := 0.10
		yaw := -side * wingAngle
		// Swept gunmetal foot rail grounded at y=0.
		addWingBox(&b.darkMetal, px, pz, yaw, 0, 0.04, 0, 0.72, 0.08, 0.62, 0)
		// Under-desk cyan ambient light strip.
		addWingBox(&b.screenPrimary, px, pz, yaw, 0, 0.06, 0.30, 0.62, 0.025, 0.02, 0)
		// Sculpted white composite outer pedestal leg.
		b.chassis.addTaperedBox(px, 0.08, pz, 0.66, 0.78, 0.56, 0.68, 0.62, -0.05, yaw)
		// Gunmetal structural rib & cooling louver recess along pedestal flank.
		addWingBox(&b.darkMetal, px, pz, yaw, side*0.33, 0.38, 0.02, 0.06, 0.48, 0.42, 0)
		for k := 0; k < 4; k++ {
			addWingBox(&b.chrome, px, pz, yaw, side*0.365, 0.24+float64(k)*0.085, 0.02, 0.015, 0.025, 0.30, 0)
		}
		// Wing sloped console deck hull.
		addWingBox(&b.chassis, px, pz, yaw, 0, 0.74, 0.02, 0.82, 0.14, 0.74, 0.18)
		// Recessed dark tactical touch surface on wing.
		addWingBox(&b.deck, px, pz, yaw, 0, 0.815, 0.04, 0.70, 0.03, 0.58, 0.18)
		// Ergonomic front padded wrist-rest lip.
		addWingBox(&b.detail, px, pz, yaw, 0, 0.72, 0.38, 0.78, 0.055, 0.075, 0)

		// Backlit touch-key banks on each wing (two clusters of illuminated LCARS-style pads).
		for row := 0; row < 3; row++ {
			for col := 0; col < 5; col++ {
				kx := -0.22 + float64(col)*0.11
				kz := -0.10 + float64(row)*0.11
				ky := 0.838 - kz*0.18
				target := &b.screenPrimary
				if (row+col)%3 == 0 {
					target = &b.screenAccent
				}
				addWingBox(target, px, pz, yaw, kx, ky, kz, 0.085, 0.014, 0.075, 0.18)
			}
		}

		// Upper rear emitter cowl on each wing.
		addWingBox(&b.chassis, px, pz, yaw, 0, 0.90, -0.30, 0.78, 0.18, 0.16, -0.12)
		addWingBox(&b.darkMetal, px, pz, yaw, 0, 0.97, -0.28, 0.68, 0.04, 0.10, 0)
		// Floating translucent cyan holo-screen above each wing emitter.
		addWingBox(&b.glass, px, pz, yaw, 0, 1.18, -0.24, 0.66, 0.34, 0.014, -0.16)
		addWingBox(&b.screenPrimary, px, pz, yaw, 0, 1.18, -0.232, 0.58, 0.27, 0.008, -0.16)
		// Holo-emitter projector bars at bottom/top of floating screen.
		addWingBox(&b.chrome, px, pz, yaw, 0, 1.00, -0.265, 0.66, 0.022, 0.032, -0.16)
		addWingBox(&b.screenAccent, px, pz, yaw, 0, 1.33, -0.215, 0.42, 0.016, 0.012, -0.16)
	}

	// Central bridge console spine & open knee-well recess.
	b.darkMetal.addBox(0, 0.035, -0.26, 1.06, 0.07, 0.24)                           // rear center base beam
	b.chassis.addTaperedBox(0, 0.07, -0.24, 0.96, 1.06, 0.20, 0.28, 0.64, -0.02, 0) // rear modesty bulkhead
	b.screenPrimary.addBox(0, 0.08, -0.12, 0.84, 0.022, 0.018)                      // central knee-well ambient bar
	// Chrome ergonomic footrest bar across knee-well.
	b.chrome.addCylinder(-0.46, 0.14, 0.04, 0.46, 0.14, 0.04, 0.018, 0.018, 12, true)
	for _, sx := range []float64{-0.44, 0.44} {
		b.darkMetal.addCylinder(sx, 0.05, -0.12, sx, 0.14, 0.04, 0.018, 0.018, 10, true)
	}

	// Central sloped tactical deck bridging both wings.
	b.chassis.addRotatedBox(0, 0.74, -0.04, 1.04, 0.14, 0.72, 0.16, 0, 0)
	b.deck.addRotatedBox(0, 0.812, -0.02, 0.92, 0.03, 0.56, 0.16, 0, 0)
	b.detail.addBox(0, 0.72, 0.30, 0.96, 0.052, 0.07)

	// Ergonomic starship flight yoke on central articulated steering column.
	b.darkMetal.addCylinder(0, 0.78, 0.08, 0, 0.88, 0.22, 0.042, 0.032, 14, true)
	b.chrome.addCylinder(0, 0.87, 0.21, 0, 0.90, 0.27, 0.026, 0.026, 12, true)
	// Central yoke hub with status indicator.
	b.darkMetal.addRotatedBox(0, 0.90, 0.29, 0.14, 0.09, 0.05, -0.18, 0, 0)
	b.screenPrimary.addRotatedBox(0, 0.91, 0.318, 0.08, 0.035, 0.01, -0.18, 0, 0)
	// Swept dual yoke crossbar & curved ergonomic grips.
	b.chrome.addCylinder(-0.18, 0.88, 0.28, 0.18, 0.88, 0.28, 0.016, 0.016, 10, true)
	for _, side := range []float64{-1, 1} {
		b.detail.addCylinder(side*0.18, 0.83, 0.285, side*0.20, 0.96, 0.265, 0.022, 0.019, 12, true)
		b.screenAccent.addSphere(side*0.195, 0.955, 0.278, 0.012, 0.012, 0.012, 6, 8)
	}

	// Right-center dual thrust throttle quadrant.
	b.darkMetal.addRotatedBox(0.32, 0.84, 0.04, 0.16, 0.04, 0.20, 0.16, 0, 0)
	for _, tx := range []float64{0.285, 0.355} {
		tilt := rng.rangeF(-0.22, 0.18)
		tipY := 0.96 + math.Cos(tilt)*0.02
		tipZ := 0.04 - math.Sin(tilt)*0.08
		b.chrome.addCylinder(tx, 0.85, 0.04, tx, tipY, tipZ, 0.009, 0.009, 8, true)
		b.detail.addRotatedBox(tx, tipY+0.01, tipZ, 0.048, 0.024, 0.038, tilt, 0, 0)
	}

	// Left-center auxiliary navigation touch-pad & backlit cluster.
	b.darkMetal.addRotatedBox(-0.32, 0.835, 0.04, 0.18, 0.022, 0.18, 0.16, 0, 0)
	b.screenPrimary.addRotatedBox(-0.32, 0.848, 0.04, 0.14, 0.01, 0.14, 0.16, 0, 0)
	for i := 0; i < 4; i++ {
		b.screenAccent.addRotatedBox(-0.38+float64(i)*0.04, 0.875, -0.14, 0.028, 0.012, 0.038, 0.16, 0, 0)
	}

	// Central elevated upper telemetry display hood & floating main tactical holo-screen.
	b.chassis.addTaperedBox(0, 0.82, -0.34, 1.02, 0.92, 0.22, 0.16, 0.22, -0.02, 0)
	b.darkMetal.addBox(0, 1.03, -0.34, 0.88, 0.035, 0.14)
	// Arched overhead holo-emitter brow connecting left & right emitter pylons.
	for _, side := range []float64{-1, 1} {
		b.chrome.addCylinder(side*0.44, 1.02, -0.34, side*0.42, 1.36, -0.28, 0.020, 0.016, 10, true)
	}
	b.chassis.addRotatedBox(0, 1.37, -0.27, 0.88, 0.04, 0.08, -0.14, 0, 0)
	b.screenPrimary.addRotatedBox(0, 1.345, -0.26, 0.72, 0.014, 0.022, -0.14, 0, 0)
	// Wide central floating translucent cyan holo-screen + tactical reticle accent bars.
	b.glass.addRotatedBox(0, 1.20, -0.28, 0.84, 0.30, 0.014, -0.12, 0, 0)
	b.screenPrimary.addRotatedBox(0, 1.20, -0.272, 0.76, 0.24, 0.008, -0.12, 0, 0)
	b.screenAccent.addRotatedBox(-0.24, 1.25, -0.265, 0.18, 0.03, 0.008, -0.12, 0, 0)
	b.screenAccent.addRotatedBox(0.24, 1.15, -0.265, 0.18, 0.03, 0.008, -0.12, 0, 0)
}

// mcnsdBuildBunker constructs a rugged sage-green Cold-War steel missile/reactor control desk
// with recessed CRT radar scopes, circular analog pressure gauges, chunky red emergency launch button,
// and toggle switches.
func mcnsdBuildBunker(b *mcnsdBuilder, rng *mcnsdRNG) {
	// Heavy dark-steel kick-plate base grounded at y=0.
	b.darkMetal.addBox(-0.84, 0.04, -0.04, 0.66, 0.08, 0.90)
	b.darkMetal.addBox(0.84, 0.04, -0.04, 0.66, 0.08, 0.90)
	b.darkMetal.addBox(0, 0.04, -0.36, 1.04, 0.08, 0.26)

	// Left and right heavy sage-green steel equipment pedestals.
	for _, side := range []float64{-1, 1} {
		px := side * 0.84
		b.chassis.addBox(px, 0.42, -0.04, 0.68, 0.68, 0.88)
		// Reinforced corner angle-iron strips.
		for _, cx := range []float64{-0.335, 0.335} {
			for _, cz := range []float64{-0.435, 0.435} {
				b.darkMetal.addBox(px+cx, 0.42, -0.04+cz, 0.032, 0.68, 0.032)
			}
		}
		// Recessed front service door + ventilation louvers + heavy chrome pull handle.
		b.darkMetal.addBox(px, 0.42, 0.405, 0.54, 0.54, 0.022)
		b.chassis.addBox(px, 0.42, 0.415, 0.48, 0.48, 0.016)
		for k := 0; k < 5; k++ {
			b.darkMetal.addBox(px, 0.24+float64(k)*0.045, 0.426, 0.36, 0.016, 0.012)
		}
		// Heavy steel door handle.
		b.chrome.addCylinder(px-side*0.16, 0.52, 0.425, px-side*0.16, 0.52, 0.455, 0.010, 0.010, 8, true)
		b.chrome.addCylinder(px-side*0.16, 0.62, 0.425, px-side*0.16, 0.62, 0.455, 0.010, 0.010, 8, true)
		b.chrome.addCylinder(px-side*0.16, 0.51, 0.455, px-side*0.16, 0.63, 0.455, 0.012, 0.012, 10, true)
	}

	// Central knee-well rear bulkhead and industrial steel pipe footrest.
	b.chassis.addBox(0, 0.42, -0.34, 1.02, 0.68, 0.26)
	b.darkMetal.addBox(0, 0.42, -0.20, 0.88, 0.50, 0.02)
	b.chrome.addCylinder(-0.49, 0.16, 0.08, 0.49, 0.16, 0.08, 0.022, 0.022, 12, true)
	for _, sx := range []float64{-0.46, 0.46} {
		b.darkMetal.addCylinder(sx, 0.16, -0.20, sx, 0.16, 0.08, 0.018, 0.018, 10, true)
	}

	// Main heavy steel desk chassis & sloped tactile control deck.
	b.chassis.addBox(0, 0.79, -0.02, 2.38, 0.09, 0.98)
	b.darkMetal.addBox(0, 0.785, 0.475, 2.40, 0.075, 0.03) // heavy front rubber/steel bumper lip
	// Sloped control console deck wedge rising toward rear.
	b.chassis.addTaperedBox(0, 0.83, 0.04, 2.32, 2.32, 0.78, 0.56, 0.12, -0.10, 0)
	b.deck.addRotatedBox(0, 0.905, 0.08, 2.18, 0.032, 0.64, 0.18, 0, 0)

	// Center-right hero feature: chunky red guarded emergency launch button on hazard base.
	bx, bz := 0.24, 0.14
	by := 0.91 - (bz-0.08)*0.18
	b.darkMetal.addRotatedBox(bx, by+0.02, bz, 0.19, 0.036, 0.19, 0.18, 0, 0)
	b.screenAccent.addRotatedBox(bx, by+0.04, bz, 0.15, 0.012, 0.15, 0.18, 0, 0) // yellow-amber collar
	b.chrome.addCylinder(bx, by+0.04, bz, bx, by+0.075, bz+0.008, 0.042, 0.042, 16, true)
	b.detail.addSphere(bx, by+0.085, bz+0.01, 0.052, 0.030, 0.052, 8, 14) // chunky red mushroom cap
	// Flip-up protective guard bars flanking the launch button.
	for _, gx := range []float64{-0.068, 0.068} {
		b.chrome.addRotatedBox(bx+gx, by+0.075, bz, 0.014, 0.085, 0.15, 0.18, 0, 0)
	}

	// Toggle switch banks (left and center-left matrices of metallic switches + indicator lamps).
	for bank := 0; bank < 2; bank++ {
		startX := -0.96 + float64(bank)*0.56
		b.darkMetal.addRotatedBox(startX+0.20, 0.922, 0.06, 0.48, 0.016, 0.36, 0.18, 0, 0)
		for row := 0; row < 3; row++ {
			for col := 0; col < 6; col++ {
				sx := startX + float64(col)*0.078
				sz := -0.05 + float64(row)*0.105
				sy := 0.922 - (sz-0.08)*0.18
				b.chrome.addCylinder(sx, sy, sz, sx, sy+0.016, sz+0.003, 0.011, 0.009, 8, true)
				// Deterministic toggle tilt up or down.
				dir := 1.0
				if rng.float64() > 0.5 {
					dir = -1.0
				}
				b.chrome.addCylinder(sx, sy+0.014, sz, sx, sy+0.046, sz+dir*0.016, 0.0045, 0.004, 6, true)
				// Small status lamp above top row.
				if row == 0 {
					lampSub := &b.screenPrimary
					if col%2 == 1 {
						lampSub = &b.screenAccent
					}
					lampSub.addSphere(sx, sy+0.018, sz-0.042, 0.010, 0.010, 0.010, 6, 8)
				}
			}
		}
	}

	// Dual heavy mechanical throttle/control-rod levers on right deck.
	b.darkMetal.addRotatedBox(0.76, 0.925, 0.08, 0.34, 0.028, 0.34, 0.18, 0, 0)
	for i := 0; i < 3; i++ {
		lx := 0.66 + float64(i)*0.10
		b.deck.addRotatedBox(lx, 0.942, 0.08, 0.024, 0.01, 0.26, 0.18, 0, 0)
		ang := rng.rangeF(-0.35, 0.35)
		topY := 1.07 + math.Cos(ang)*0.02
		topZ := 0.08 + math.Sin(ang)*0.09
		b.chrome.addCylinder(lx, 0.93, 0.08, lx, topY, topZ, 0.009, 0.008, 8, true)
		b.detail.addCylinder(lx-0.032, topY, topZ, lx+0.032, topY, topZ, 0.018, 0.018, 10, true)
	}

	// Rotary Bakelite selector dials and recessed trackball in center-front.
	for i := 0; i < 3; i++ {
		dx := -0.22 + float64(i)*0.11
		dz := 0.24
		dy := 0.895
		b.chrome.addCylinder(dx, dy, dz, dx, dy+0.012, dz, 0.032, 0.032, 14, true)
		b.darkMetal.addCylinder(dx, dy+0.012, dz, dx, dy+0.034, dz, 0.022, 0.018, 12, true)
	}
	// Recessed steel trackball housing.
	b.chrome.addHollowRing(-0.02, 0.90, 0.04, -0.02, 0.922, 0.04, 0.056, 0.042, 16)
	b.detail.addSphere(-0.02, 0.916, 0.04, 0.040, 0.040, 0.040, 10, 14)

	// Elevated heavy steel upper telemetry display hood.
	b.chassis.addTaperedBox(0, 0.93, -0.32, 2.34, 2.28, 0.40, 0.32, 0.44, -0.02, 0)
	b.darkMetal.addRotatedBox(0, 1.15, -0.135, 2.18, 0.36, 0.03, -0.14, 0, 0)

	// Two deep-recessed green-phosphor CRT radar scopes (left & right upper hood).
	for _, sx := range []float64{-0.70, 0.70} {
		// Deep recessed rectangular hood shroud.
		b.darkMetal.addRotatedBox(sx, 1.16, -0.10, 0.50, 0.30, 0.08, -0.14, 0, 0)
		// Circular CRT bezel ring & glowing phosphor radar screen.
		b.chrome.addHollowRing(sx, 1.16, -0.12, sx, 1.16, -0.06, 0.135, 0.112, 20)
		b.screenPrimary.addCylinder(sx, 1.16, -0.115, sx, 1.16, -0.095, 0.110, 0.110, 20, true)
		b.glass.addSphere(sx, 1.16, -0.095, 0.108, 0.108, 0.018, 8, 16)
		// Radar crosshair ribs & tuning knobs beside scope.
		b.darkMetal.addRotatedBox(sx, 1.16, -0.075, 0.21, 0.006, 0.006, -0.14, 0, 0)
		b.darkMetal.addRotatedBox(sx, 1.16, -0.075, 0.006, 0.21, 0.006, -0.14, 0, 0)
		for k := 0; k < 3; k++ {
			b.chrome.addCylinder(sx+0.19, 1.07+float64(k)*0.08, -0.11, sx+0.19, 1.07+float64(k)*0.08, -0.075, 0.016, 0.014, 10, true)
		}
	}

	// Center bank of 4 circular analog pressure/radiation gauges with brass rims and indicator needles.
	for i := 0; i < 4; i++ {
		gx := -0.30 + float64(i)*0.20
		gy := 1.16
		gz := -0.115
		b.chrome.addHollowRing(gx, gy, gz-0.015, gx, gy, gz+0.025, 0.076, 0.062, 18)
		b.screenAccent.addCylinder(gx, gy, gz-0.012, gx, gy, gz+0.002, 0.061, 0.061, 18, true)
		b.glass.addCylinder(gx, gy, gz+0.016, gx, gy, gz+0.022, 0.061, 0.061, 16, true)
		// Angled dial needle.
		needleAng := rng.rangeF(-1.1, 1.1)
		b.darkMetal.addRotatedBox(gx+math.Sin(needleAng)*0.022, gy+math.Cos(needleAng)*0.022, gz+0.008, 0.008, 0.048, 0.006, 0, 0, -needleAng)
		b.darkMetal.addCylinder(gx, gy, gz+0.002, gx, gy, gz+0.014, 0.010, 0.010, 10, true)
	}

	// Top-mounted warning beacon lamps & status annunciator bar.
	for _, bx := range []float64{-0.92, 0.92} {
		b.darkMetal.addCylinder(bx, 1.36, -0.32, bx, 1.39, -0.32, 0.042, 0.036, 14, true)
		b.screenAccent.addCylinder(bx, 1.39, -0.32, bx, 1.45, -0.32, 0.032, 0.028, 14, true)
		b.screenAccent.addSphere(bx, 1.45, -0.32, 0.028, 0.024, 0.028, 8, 14)
	}
	b.darkMetal.addBox(0, 1.385, -0.30, 0.86, 0.032, 0.10)
	for i := 0; i < 6; i++ {
		b.screenPrimary.addBox(-0.32+float64(i)*0.128, 1.385, -0.248, 0.088, 0.020, 0.012)
	}
}

// mcnsdBuildSecurity constructs a sleek dark-steel guard-room CCTV monitoring desk
// crowned by a curved bank of 6 widescreen surveillance monitors, desktop microphone,
// keyboard, PTZ controller, and coffee mug.
func mcnsdBuildSecurity(b *mcnsdBuilder, rng *mcnsdRNG) {
	// Left lockable steel drawer pedestal grounded at y=0.
	b.darkMetal.addBox(-0.90, 0.025, 0.0, 0.50, 0.05, 0.82)
	b.chassis.addBox(-0.90, 0.39, 0.0, 0.48, 0.68, 0.80)
	for d := 0; d < 3; d++ {
		dy := 0.17 + float64(d)*0.21
		b.darkMetal.addBox(-0.90, dy, 0.405, 0.42, 0.18, 0.018)
		b.chrome.addBox(-0.90, dy+0.04, 0.422, 0.16, 0.016, 0.022)
	}

	// Right rack-mount DVR/NVR surveillance server tower grounded at y=0.
	b.darkMetal.addBox(0.90, 0.025, 0.0, 0.52, 0.05, 0.82)
	b.chassis.addBox(0.90, 0.39, 0.0, 0.50, 0.68, 0.80)
	b.darkMetal.addBox(0.90, 0.39, 0.402, 0.44, 0.62, 0.016)
	for u := 0; u < 5; u++ {
		uy := 0.16 + float64(u)*0.115
		b.deck.addBox(0.90, uy, 0.412, 0.40, 0.092, 0.014)
		// Rack drive bays & blinking status LEDs.
		b.chrome.addBox(0.75, uy, 0.422, 0.016, 0.06, 0.016)
		b.chrome.addBox(1.05, uy, 0.422, 0.016, 0.06, 0.016)
		ledSub := &b.screenPrimary
		if u == 1 || u == 3 {
			ledSub = &b.screenAccent
		}
		ledSub.addBox(0.98, uy+0.02, 0.422, 0.018, 0.012, 0.010)
	}

	// Central open knee-well with rear modesty cable panel & steel footrest bar.
	b.chassis.addBox(0, 0.44, -0.34, 1.34, 0.56, 0.04)
	b.darkMetal.addBox(0, 0.58, -0.28, 1.24, 0.07, 0.12) // under-desk cable management tray
	b.chrome.addCylinder(-0.64, 0.14, -0.08, 0.64, 0.14, -0.08, 0.016, 0.016, 12, true)

	// Main dark matte laminate desktop with beveled front edge & steel perimeter frame.
	b.darkMetal.addBox(0, 0.74, 0.0, 2.38, 0.04, 0.96)
	b.deck.addBox(0, 0.77, 0.01, 2.34, 0.032, 0.92)
	b.chrome.addBox(0, 0.77, 0.475, 2.34, 0.026, 0.014)

	// Elevated monitor riser shelf & brushed aluminum articulated VESA mount poles.
	b.chassis.addBox(0, 0.84, -0.28, 2.18, 0.036, 0.28)
	for _, px := range []float64{-0.82, 0.0, 0.82} {
		b.darkMetal.addBox(px, 0.805, -0.28, 0.08, 0.04, 0.22)
		b.chrome.addCylinder(px, 0.85, -0.36, px, 1.38, -0.36, 0.022, 0.022, 12, true)
	}
	// Curved dual horizontal VESA rail bars.
	for _, ry := range []float64{1.02, 1.32} {
		b.darkMetal.addBox(0, ry, -0.35, 1.72, 0.032, 0.032)
	}

	// Curved bank of 6 widescreen surveillance monitors (2 rows x 3 columns, angled inward).
	monW := 0.64
	monH := 0.34
	colConfigs := []struct {
		x, z, yaw float64
	}{
		{-0.68, -0.18, 0.28},
		{0.0, -0.27, 0.0},
		{0.68, -0.18, -0.28},
	}
	rowConfigs := []struct {
		y, pitch float64
	}{
		{1.03, -0.04},
		{1.40, 0.12},
	}
	for rIdx, row := range rowConfigs {
		for cIdx, col := range colConfigs {
			// VESA bracket neck connecting rail to monitor back.
			b.darkMetal.addRotatedBox(col.x, row.y, col.z-0.06, 0.10, 0.09, 0.10, 0, col.yaw, 0)
			// Monitor rear housing & slim bezel frame.
			b.darkMetal.addRotatedBox(col.x, row.y, col.z, monW, monH, 0.036, row.pitch, col.yaw, 0)
			// Glowing widescreen CCTV feed screen.
			c, s := math.Cos(col.yaw), math.Sin(col.yaw)
			fwdX, fwdZ := s*0.020, c*0.020
			b.screenPrimary.addRotatedBox(col.x+fwdX, row.y, col.z+fwdZ, monW-0.036, monH-0.036, 0.008, row.pitch, col.yaw, 0)
			// Recording/active red LED on lower-right bezel corner.
			ledOffX := (monW*0.42)*c + fwdX*1.15
			ledOffZ := -(monW*0.42)*s + fwdZ*1.15
			ledSub := &b.screenAccent
			if (rIdx+cIdx)%2 == 0 {
				ledSub = &b.screenPrimary
			}
			ledSub.addRotatedBox(col.x+ledOffX, row.y-monH*0.46, col.z+ledOffZ, 0.018, 0.008, 0.008, row.pitch, col.yaw, 0)
		}
	}

	// Guard-room desktop prop 1: Mechanical keyboard + keycap rows + mouse & mousepad.
	kx, kz := -0.16, 0.24
	b.darkMetal.addRotatedBox(kx, 0.798, kz, 0.44, 0.024, 0.16, 0.08, 0, 0)
	for r := 0; r < 4; r++ {
		for c := 0; c < 11; c++ {
			b.deck.addRotatedBox(kx-0.185+float64(c)*0.037, 0.814-float64(r)*0.002, kz-0.048+float64(r)*0.032, 0.028, 0.010, 0.024, 0.08, 0, 0)
		}
	}
	// Mousepad & ergonomic mouse.
	b.darkMetal.addBox(0.24, 0.789, 0.24, 0.24, 0.005, 0.22)
	b.chassis.addSphere(0.24, 0.806, 0.24, 0.034, 0.018, 0.056, 8, 12)
	b.screenAccent.addBox(0.24, 0.822, 0.215, 0.008, 0.006, 0.016) // scroll wheel LED

	// Guard-room desktop prop 2: PTZ CCTV camera joystick controller on left side.
	jx, jz := -0.68, 0.20
	b.darkMetal.addRotatedBox(jx, 0.81, jz, 0.30, 0.048, 0.22, 0.14, 0.12, 0)
	b.chrome.addCylinder(jx+0.06, 0.83, jz+0.01, jx+0.06, 0.92, jz+0.01, 0.010, 0.012, 10, true)
	b.darkMetal.addSphere(jx+0.06, 0.935, jz+0.01, 0.024, 0.028, 0.024, 8, 12)
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			b.screenPrimary.addRotatedBox(jx-0.08+float64(c)*0.034, 0.842, jz-0.04+float64(r)*0.034, 0.022, 0.008, 0.022, 0.14, 0.12, 0)
		}
	}

	// Guard-room desktop prop 3: Gooseneck PA/intercom desktop microphone on weighted base.
	mx, mz := 0.56, 0.14
	b.darkMetal.addBox(mx, 0.802, mz, 0.13, 0.032, 0.15)
	b.screenAccent.addBox(mx, 0.820, mz+0.045, 0.048, 0.010, 0.026) // push-to-talk red bar
	// Curved gooseneck stem & foam windscreen head.
	b.chrome.addCylinder(mx, 0.818, mz-0.03, mx, 0.95, mz-0.01, 0.007, 0.006, 8, true)
	b.chrome.addCylinder(mx, 0.95, mz-0.01, mx-0.02, 1.03, mz+0.05, 0.006, 0.006, 8, true)
	b.darkMetal.addSphere(mx-0.026, 1.042, mz+0.065, 0.018, 0.018, 0.028, 8, 12)

	// Guard-room desktop prop 4: Ceramic coffee mug with curved handle on coaster.
	cx := 0.84 + rng.rangeF(-0.04, 0.04)
	cz := 0.24 + rng.rangeF(-0.03, 0.03)
	b.darkMetal.addCylinder(cx, 0.786, cz, cx, 0.792, cz, 0.054, 0.054, 16, true) // coaster
	b.detail.addHollowRing(cx, 0.792, cz, cx, 0.892, cz, 0.042, 0.035, 18)        // mug wall
	b.detail.addCylinder(cx, 0.792, cz, cx, 0.802, cz, 0.042, 0.042, 18, true)    // mug bottom
	b.darkMetal.addCylinder(cx, 0.865, cz, cx, 0.870, cz, 0.034, 0.034, 16, true) // dark coffee surface
	// Curved mug handle.
	b.detail.addTorusArc(cx+0.040, 0.842, cz, 0.026, 0.0075, -math.Pi*0.48, math.Pi*0.48, 10, 8, 0, 0, 0)
}

func mcnsdBuild(opts mcnsdOptions) (*scenemodel.Built, mcnsdReport, error) {
	rng := mcnsdNewRNG(opts.Seed)
	var b mcnsdBuilder

	switch opts.Style {
	case "bridge":
		mcnsdBuildBridge(&b, rng)
	case "bunker":
		mcnsdBuildBunker(&b, rng)
	case "security":
		mcnsdBuildSecurity(&b, rng)
	default:
		return nil, mcnsdReport{}, fmt.Errorf("gen mesh console: unsupported style %q", opts.Style)
	}

	// Compute raw bounds to normalize/scale to exact requested (Width, Height, Depth),
	// center X and Z around 0, and ground minY at y = 0.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range b.allSubmeshes() {
		for _, v := range sub.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}

	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]
	if rawW <= 1e-6 || rawH <= 1e-6 || rawD <= 1e-6 {
		return nil, mcnsdReport{}, fmt.Errorf("gen mesh console: empty geometry for style %q", opts.Style)
	}

	sx := opts.Width / rawW
	sy := opts.Height / rawH
	sz := opts.Depth / rawD
	cx := (rawMin[0] + rawMax[0]) * 0.5
	cz := (rawMin[2] + rawMax[2]) * 0.5
	minY := rawMin[1]

	for _, sub := range b.allSubmeshes() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := sub.normals[i]
			nx, ny, nz := mcnsdNormalize3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz)
			sub.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}

	pal := mcnsdResolvePalette(opts.Style, opts.Lit)
	type mcnsdSlot struct {
		name      string
		sub       *mcnsdSubmesh
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []mcnsdSlot{
		{name: "console_chassis", sub: &b.chassis, color: pal.chassisColor, roughness: pal.chassisRough, metallic: pal.chassisMetal},
		{name: "console_dark_metal", sub: &b.darkMetal, color: pal.darkColor, roughness: pal.darkRough, metallic: pal.darkMetal},
		{name: "console_chrome", sub: &b.chrome, color: pal.chromeColor, roughness: pal.chromeRough, metallic: pal.chromeMetal},
		{name: "console_deck", sub: &b.deck, color: pal.deckColor, roughness: pal.deckRough, metallic: pal.deckMetal},
		{name: "console_screen_primary", sub: &b.screenPrimary, color: pal.screenPrimaryColor, roughness: 0.16, metallic: 0.08, emissive: pal.screenPrimaryEmiss},
		{name: "console_screen_accent", sub: &b.screenAccent, color: pal.screenAccentColor, roughness: 0.22, metallic: 0.08, emissive: pal.screenAccentEmiss},
		{name: "console_detail", sub: &b.detail, color: pal.detailColor, roughness: pal.detailRough, metallic: pal.detailMetal},
		{name: "console_glass", sub: &b.glass, color: pal.glassColor, roughness: 0.08, metallic: 0.14},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.WithArea(sl.sub.positions, sl.sub.indices),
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

	nodeName := "consoledesk_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mcnsdReport{}, fmt.Errorf("gen mesh console: build scene graph: %w", err)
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

	rep := mcnsdReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   mcnsdCleanVec3(bMin),
		BoundsMax:   mcnsdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcnsdWriteGLB(outPath string, opts mcnsdOptions) (mcnsdReport, error) {
	built, rep, err := mcnsdBuild(opts)
	if err != nil {
		return mcnsdReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcnsdReport{}, fmt.Errorf("gen mesh console: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mcnsdReport{}, fmt.Errorf("gen mesh console: mkdir: %w", err)
	}
	if err := mcnsdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcnsdReport{}, fmt.Errorf("gen mesh console: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mcnsdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshconsole-*.tmp")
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
