package meshi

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshironmaidenCommand = &clikit.Command{
	Name:    "meshironmaiden",
	Summary: "Generate procedural gothic iron maiden, spiked reliquary coffin, and crypt standing sarcophagus GLBs",
	Define:  mimdDefine,
}

const (
	mimdDefaultStyle  = "gothic"
	mimdDefaultWidth  = 0.95
	mimdDefaultDepth  = 0.78
	mimdDefaultHeight = 2.25
	mimdDefaultOpen   = 0.35
	mimdDefaultSeed   = int64(1)

	mimdMinWidth  = 0.4
	mimdMaxWidth  = 3.0
	mimdMinDepth  = 0.35
	mimdMaxDepth  = 2.5
	mimdMinHeight = 1.0
	mimdMaxHeight = 5.0
	mimdMaxAngle  = 1.85 // ~106 deg outward swing per door
)

type mimdOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Spikes bool
	Chains bool
	Seed   int64
}

type mimdReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Spikes    bool       `json:"spikes"`
	Chains    bool       `json:"chains"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mimdResult struct {
	clikit.Result
	mimdReport
}

func mimdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    float64
		spikes  bool
		chains  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mimdDefaultStyle, "sarcophagus `style`: gothic, reliquary, or crypt")
	fs.Float64Var(&width, "width", mimdDefaultWidth, "overall shoulder `width` in meters (0.4..3.0)")
	fs.Float64Var(&depth, "depth", mimdDefaultDepth, "overall front-to-back `depth` in meters (0.35..2.5)")
	fs.Float64Var(&height, "height", mimdDefaultHeight, "overall upright `height` in meters (1.0..5.0)")
	fs.Float64Var(&open, "open", mimdDefaultOpen, "twin door `open` fraction (0.0 closed .. 1.0 wide open)")
	fs.BoolVar(&spikes, "spikes", true, "include internal forged spikes lining door interiors and chamber")
	fs.BoolVar(&chains, "chains", true, "include padlock hasp, draped iron chains, or candle sconces")
	fs.Int64Var(&seed, "seed", mimdDefaultSeed, "deterministic PRNG `seed` for weathering, spike, chain, and candle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ironmaiden takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ironmaiden needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mimdValidStyle(style) {
			return clikit.Usagef("-style must be gothic, reliquary, or crypt, got %q", style)
		}

		if !mimdFinite(width) || width < mimdMinWidth || width > mimdMaxWidth {
			return clikit.Usagef("-width must be in [%.2f, %.2f], got %v", mimdMinWidth, mimdMaxWidth, width)
		}
		if !mimdFinite(depth) || depth < mimdMinDepth || depth > mimdMaxDepth {
			return clikit.Usagef("-depth must be in [%.2f, %.2f], got %v", mimdMinDepth, mimdMaxDepth, depth)
		}
		if !mimdFinite(height) || height < mimdMinHeight || height > mimdMaxHeight {
			return clikit.Usagef("-height must be in [%.2f, %.2f], got %v", mimdMinHeight, mimdMaxHeight, height)
		}
		if !mimdFinite(open) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be in [0, 1], got %v", open)
		}

		opts := mimdOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Spikes: spikes,
			Chains: chains,
			Seed:   seed,
		}

		rep, err := mimdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mimdResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshironmaiden"},
			mimdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, open=%.2f, spikes=%t, chains=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Spikes, rep.Chains, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mimdValidStyle(style string) bool {
	switch style {
	case "gothic", "reliquary", "crypt":
		return true
	default:
		return false
	}
}

func mimdFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mimdRNG struct {
	state uint64
}

func mimdNewRNG(seed int64) *mimdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mimdRNG{state: s}
}

func (r *mimdRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mimdRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mimdRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Materials & Mesh Builder
// -----------------------------------------------------------------------------

type mimdMatSpec struct {
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

func mimdMaterials() map[string]mimdMatSpec {
	return map[string]mimdMatSpec{
		"rusted_iron":    {color: [3]float32{0.19, 0.16, 0.14}, roughness: 0.64, metallic: 0.78},
		"dark_iron":      {color: [3]float32{0.11, 0.11, 0.12}, roughness: 0.50, metallic: 0.85},
		"honed_steel":    {color: [3]float32{0.62, 0.64, 0.68}, roughness: 0.24, metallic: 0.94},
		"aged_bronze":    {color: [3]float32{0.42, 0.31, 0.18}, roughness: 0.38, metallic: 0.86},
		"gilded_gold":    {color: [3]float32{0.82, 0.66, 0.25}, roughness: 0.25, metallic: 0.94},
		"obsidian_slate": {color: [3]float32{0.08, 0.08, 0.10}, roughness: 0.22, metallic: 0.10},
		"crypt_stone":    {color: [3]float32{0.34, 0.33, 0.30}, roughness: 0.86, metallic: 0.0},
		"dark_stone":     {color: [3]float32{0.20, 0.20, 0.19}, roughness: 0.88, metallic: 0.0},
		"carved_bone":    {color: [3]float32{0.72, 0.68, 0.58}, roughness: 0.68, metallic: 0.0},
		"crimson_velvet": {color: [3]float32{0.32, 0.05, 0.06}, roughness: 0.88, metallic: 0.0},
		"emissive_ruby":  {color: [3]float32{0.65, 0.04, 0.08}, emissive: [3]float32{1.20, 0.10, 0.14}, roughness: 0.14, metallic: 0.08},
		"candle_wax":     {color: [3]float32{0.84, 0.79, 0.66}, roughness: 0.72, metallic: 0.0},
		"emissive_flame": {color: [3]float32{1.0, 0.72, 0.22}, emissive: [3]float32{2.20, 1.15, 0.24}, roughness: 0.20, metallic: 0.0},
	}
}

type mimdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mimdBuilder struct {
	specs    map[string]mimdMatSpec
	subs     map[string]*mimdSubmesh
	matOrder []string

	// Active rigid Y-rotation around vertical hinge pivot (for swinging doors).
	hasRot bool
	pivotX float64
	pivotZ float64
	cosY   float64
	sinY   float64
}

func mimdNewBuilder() *mimdBuilder {
	return &mimdBuilder{
		specs: mimdMaterials(),
		subs:  make(map[string]*mimdSubmesh),
	}
}

func (b *mimdBuilder) sub(mat string) *mimdSubmesh {
	if s, ok := b.subs[mat]; ok {
		return s
	}
	s := &mimdSubmesh{}
	b.subs[mat] = s
	b.matOrder = append(b.matOrder, mat)
	return s
}

func (b *mimdBuilder) setHingeTransform(pivotX, pivotZ, angleY float64) {
	if math.Abs(angleY) < 1e-9 {
		b.hasRot = false
		return
	}
	b.hasRot = true
	b.pivotX = pivotX
	b.pivotZ = pivotZ
	b.cosY = math.Cos(angleY)
	b.sinY = math.Sin(angleY)
}

func (b *mimdBuilder) clearTransform() {
	b.hasRot = false
}

func (b *mimdBuilder) xformPos(x, y, z float64) math3d.Vec3 {
	if b.hasRot {
		dx := x - b.pivotX
		dz := z - b.pivotZ
		rx := dx*b.cosY + dz*b.sinY + b.pivotX
		rz := -dx*b.sinY + dz*b.cosY + b.pivotZ
		return math3d.Vec3{X: float32(rx), Y: float32(y), Z: float32(rz)}
	}
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func (b *mimdBuilder) xformNorm(nx, ny, nz float64) math3d.Vec3 {
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	nx /= l
	ny /= l
	nz /= l
	if b.hasRot {
		rx := nx*b.cosY + nz*b.sinY
		rz := -nx*b.sinY + nz*b.cosY
		return math3d.Vec3{X: float32(rx), Y: float32(ny), Z: float32(rz)}
	}
	return math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
}

func (b *mimdBuilder) addVert(s *mimdSubmesh, x, y, z, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, b.xformPos(x, y, z))
	s.normals = append(s.normals, b.xformNorm(nx, ny, nz))
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mimdBuilder) addQuad(mat string, p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p3[0] - p0[0], p3[1] - p0[1], p3[2] - p0[2]}
	nx := e1[1]*e2[2] - e1[2]*e2[1]
	ny := e1[2]*e2[0] - e1[0]*e2[2]
	nz := e1[0]*e2[1] - e1[1]*e2[0]
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-10 {
		return
	}
	nx /= nLen
	ny /= nLen
	nz /= nLen

	uLen := math.Sqrt(e1[0]*e1[0]+e1[1]*e1[1]+e1[2]*e1[2]) * uvScale
	vLen := math.Sqrt(e2[0]*e2[0]+e2[1]*e2[1]+e2[2]*e2[2]) * uvScale

	s := b.sub(mat)
	i0 := b.addVert(s, p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := b.addVert(s, p1[0], p1[1], p1[2], nx, ny, nz, uLen, 0)
	i2 := b.addVert(s, p2[0], p2[1], p2[2], nx, ny, nz, uLen, vLen)
	i3 := b.addVert(s, p3[0], p3[1], p3[2], nx, ny, nz, 0, vLen)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mimdBuilder) addTri(mat string, p0, p1, p2 [3]float64, uvScale float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx := e1[1]*e2[2] - e1[2]*e2[1]
	ny := e1[2]*e2[0] - e1[0]*e2[2]
	nz := e1[0]*e2[1] - e1[1]*e2[0]
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-10 {
		return
	}
	nx /= nLen
	ny /= nLen
	nz /= nLen

	u1 := math.Sqrt(e1[0]*e1[0]+e1[1]*e1[1]+e1[2]*e1[2]) * uvScale
	v2 := math.Sqrt(e2[0]*e2[0]+e2[1]*e2[1]+e2[2]*e2[2]) * uvScale

	s := b.sub(mat)
	i0 := b.addVert(s, p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := b.addVert(s, p1[0], p1[1], p1[2], nx, ny, nz, u1, 0)
	i2 := b.addVert(s, p2[0], p2[1], p2[2], nx, ny, nz, u1*0.5, v2)
	s.indices = append(s.indices, i0, i1, i2)
}

func (b *mimdBuilder) addBox(mat string, cx, cy, cz, sx, sy, sz float64) {
	b.addRotBox(mat, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (b *mimdBuilder) addRotBox(mat string, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cX, sX := math.Cos(rx), math.Sin(rx)
	cY, sY := math.Cos(ry), math.Sin(ry)
	cZ, sZ := math.Cos(rz), math.Sin(rz)

	rot := func(x, y, z float64) [3]float64 {
		// Z -> X -> Y Euler order
		x1 := x*cZ - y*sZ
		y1 := x*sZ + y*cZ
		z1 := z

		y2 := y1*cX - z1*sX
		z2 := y1*sX + z1*cX
		x2 := x1

		x3 := x2*cY + z2*sY
		z3 := -x2*sY + z2*cY
		return [3]float64{x3, y2, z3}
	}

	v := func(x, y, z float64) [3]float64 {
		p := rot(x, y, z)
		return [3]float64{cx + p[0], cy + p[1], cz + p[2]}
	}

	c000 := v(-hx, -hy, -hz)
	c100 := v(+hx, -hy, -hz)
	c110 := v(+hx, +hy, -hz)
	c010 := v(-hx, +hy, -hz)
	c001 := v(-hx, -hy, +hz)
	c101 := v(+hx, -hy, +hz)
	c111 := v(+hx, +hy, +hz)
	c011 := v(-hx, +hy, +hz)

	// Outward CCW faces
	b.addQuad(mat, c001, c101, c111, c011, 1.0) // +Z front
	b.addQuad(mat, c100, c000, c010, c110, 1.0) // -Z back
	b.addQuad(mat, c101, c100, c110, c111, 1.0) // +X right
	b.addQuad(mat, c000, c001, c011, c010, 1.0) // -X left
	b.addQuad(mat, c011, c111, c110, c010, 1.0) // +Y top
	b.addQuad(mat, c000, c100, c101, c001, 1.0) // -Y bottom
}

func (b *mimdBuilder) addCylinder(mat string, x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) {
		return
	}
	if segs < 3 {
		segs = 3
	}

	ux, uy, uz := dx/length, dy/length, dz/length
	// Build orthonormal basis (rx,ry,rz), (fx,fy,fz) such that right x fwd = up.
	var ax, ay, az float64
	if math.Abs(uy) < 0.9 {
		ay = 1
	} else {
		ax = 1
	}
	// right = normalize(a x up)
	rx := ay*uz - az*uy
	ry := az*ux - ax*uz
	rz := ax*uy - ay*ux
	rLen := math.Sqrt(rx*rx + ry*ry + rz*rz)
	rx /= rLen
	ry /= rLen
	rz /= rLen
	// fwd = up x right
	fx := uy*rz - uz*ry
	fy := uz*rx - ux*rz
	fz := ux*ry - uy*rx

	slope := (r0 - r1) / length
	s := b.sub(mat)

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		rad0x := rx*c0 + fx*s0
		rad0y := ry*c0 + fy*s0
		rad0z := rz*c0 + fz*s0

		rad1x := rx*c1 + fx*s1
		rad1y := ry*c1 + fy*s1
		rad1z := rz*c1 + fz*s1

		n0x, n0y, n0z := rad0x+ux*slope, rad0y+uy*slope, rad0z+uz*slope
		n1x, n1y, n1z := rad1x+ux*slope, rad1y+uy*slope, rad1z+uz*slope

		bx0, by0, bz0 := x0+rad0x*r0, y0+rad0y*r0, z0+rad0z*r0
		bx1, by1, bz1 := x0+rad1x*r0, y0+rad1y*r0, z0+rad1z*r0
		tx0, ty0, tz0 := x1+rad0x*r1, y1+rad0y*r1, z1+rad0z*r1
		tx1, ty1, tz1 := x1+rad1x*r1, y1+rad1y*r1, z1+rad1z*r1

		if r1 <= 1e-7 {
			// Cone pointing to (x1,y1,z1)
			am := 0.5 * (a0 + a1)
			cm, sm := math.Cos(am), math.Sin(am)
			rmx := rx*cm + fx*sm + ux*slope
			rmy := ry*cm + fy*sm + uy*slope
			rmz := rz*cm + fz*sm + uz*slope
			ib0 := b.addVert(s, bx0, by0, bz0, n0x, n0y, n0z, u0, 0)
			ib1 := b.addVert(s, bx1, by1, bz1, n1x, n1y, n1z, u1, 0)
			itip := b.addVert(s, x1, y1, z1, rmx, rmy, rmz, 0.5*(u0+u1), length)
			s.indices = append(s.indices, ib0, ib1, itip)
		} else if r0 <= 1e-7 {
			// Inverted cone from (x0,y0,z0)
			am := 0.5 * (a0 + a1)
			cm, sm := math.Cos(am), math.Sin(am)
			rmx := rx*cm + fx*sm + ux*slope
			rmy := ry*cm + fy*sm + uy*slope
			rmz := rz*cm + fz*sm + uz*slope
			ib := b.addVert(s, x0, y0, z0, rmx, rmy, rmz, 0.5*(u0+u1), 0)
			it1 := b.addVert(s, tx1, ty1, tz1, n1x, n1y, n1z, u1, length)
			it0 := b.addVert(s, tx0, ty0, tz0, n0x, n0y, n0z, u0, length)
			s.indices = append(s.indices, ib, it1, it0)
		} else {
			ib0 := b.addVert(s, bx0, by0, bz0, n0x, n0y, n0z, u0, 0)
			ib1 := b.addVert(s, bx1, by1, bz1, n1x, n1y, n1z, u1, 0)
			it1 := b.addVert(s, tx1, ty1, tz1, n1x, n1y, n1z, u1, length)
			it0 := b.addVert(s, tx0, ty0, tz0, n0x, n0y, n0z, u0, length)
			s.indices = append(s.indices, ib0, ib1, it1, ib0, it1, it0)
		}
	}

	if cap0 && r0 > 1e-7 {
		ic := b.addVert(s, x0, y0, z0, -ux, -uy, -uz, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			px := x0 + (rx*ca+fx*sa)*r0
			py := y0 + (ry*ca+fy*sa)*r0
			pz := z0 + (rz*ca+fz*sa)*r0
			ring[i] = b.addVert(s, px, py, pz, -ux, -uy, -uz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.indices = append(s.indices, ic, ring[next], ring[i])
		}
	}

	if cap1 && r1 > 1e-7 {
		ic := b.addVert(s, x1, y1, z1, ux, uy, uz, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			px := x1 + (rx*ca+fx*sa)*r1
			py := y1 + (ry*ca+fy*sa)*r1
			pz := z1 + (rz*ca+fz*sa)*r1
			ring[i] = b.addVert(s, px, py, pz, ux, uy, uz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.indices = append(s.indices, ic, ring[i], ring[next])
		}
	}
}

func (b *mimdBuilder) addSphere(mat string, cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 {
		return
	}
	if rings < 3 {
		rings = 3
	}
	if segs < 4 {
		segs = 4
	}
	s := b.sub(mat)
	base := uint32(len(s.positions))
	cols := segs + 1
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for c := 0; c <= segs; c++ {
			u := float64(c) / float64(segs)
			th := 2.0 * math.Pi * u
			st, ct := math.Sin(th), math.Cos(th)
			dx, dy, dz := sp*ct, cp, sp*st
			b.addVert(s, cx+dx*rx, cy+dy*ry, cz+dz*rz, dx/rx, dy/ry, dz/rz, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for c := 0; c < segs; c++ {
			i00 := base + uint32(r*cols+c)
			i01 := base + uint32(r*cols+c+1)
			i10 := base + uint32((r+1)*cols+c)
			i11 := base + uint32((r+1)*cols+c+1)
			if r > 0 {
				s.indices = append(s.indices, i00, i01, i11)
			}
			if r < rings-1 {
				s.indices = append(s.indices, i00, i11, i10)
			}
		}
	}
}

// addTorus adds a torus centered at (cx,cy,cz). axis: 0=X, 1=Y, 2=Z.
func (b *mimdBuilder) addTorus(mat string, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs, axis int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	s := b.sub(mat)
	base := uint32(len(s.positions))
	cols := minorSegs + 1

	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		th := 2.0 * math.Pi * u
		ct, st := math.Cos(th), math.Sin(th)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			ph := 2.0 * math.Pi * v
			cp, sp := math.Cos(ph), math.Sin(ph)

			rr := majorR + minorR*cp
			// Local coords with torus axis = Z
			lx, ly, lz := rr*ct, rr*st, minorR*sp
			nx, ny, nz := cp*ct, cp*st, sp

			var px, py, pz, wnx, wny, wnz float64
			switch axis {
			case 0: // axis X
				px, py, pz = lz, lx, ly
				wnx, wny, wnz = nz, nx, ny
			case 1: // axis Y
				px, py, pz = lx, lz, -ly
				wnx, wny, wnz = nx, nz, -ny
			default: // axis Z
				px, py, pz = lx, ly, lz
				wnx, wny, wnz = nx, ny, nz
			}
			b.addVert(s, cx+px, cy+py, cz+pz, wnx, wny, wnz, u*2, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i00 := base + uint32(i*cols+j)
			i10 := base + uint32((i+1)*cols+j)
			i11 := base + uint32((i+1)*cols+j+1)
			i01 := base + uint32(i*cols+j+1)
			s.indices = append(s.indices, i00, i10, i11, i00, i11, i01)
		}
	}
}

// addChain drapes a catenary iron chain of interlocking torus links from p0 to p1.
func (b *mimdBuilder) addChain(mat string, p0, p1 [3]float64, sag float64, links int, linkR, wireR float64) {
	if links < 2 {
		links = 2
	}
	for i := 0; i < links; i++ {
		t := (float64(i) + 0.5) / float64(links)
		x := p0[0] + (p1[0]-p0[0])*t
		y := p0[1] + (p1[1]-p0[1])*t - 4.0*sag*t*(1.0-t)
		z := p0[2] + (p1[2]-p0[2])*t
		axis := 2
		if i%2 == 1 {
			axis = 0
		}
		b.addTorus(mat, x, y, z, linkR, wireR, 8, 5, axis)
	}
}

// -----------------------------------------------------------------------------
// Tapered Upright Coffin / Sarcophagus Shell Helpers
// -----------------------------------------------------------------------------

type mimdProfileRing struct {
	y     float64
	halfW float64 // half outer width at this Y
	backZ float64 // rear outer Z (negative)
	hingZ float64 // front hinge plane Z (positive)
	front float64 // frontmost door center Z (positive, >= hingZ)
	sideW float64 // half width of rear flat face (creates hexagonal coffin facets)
}

// mimdBuildChamberBack constructs the hollow rear half of a coffin/sarcophagus
// from stacked profile rings, with outer walls, inner cavity walls, floor, and top hood.
func (b *mimdBuilder) addHollowChamberBack(outerMat, innerMat string, rings []mimdProfileRing, wallT float64) {
	if len(rings) < 2 {
		return
	}
	// Outer back 3-facet path from left hinge -> left rear corner -> right rear corner -> right hinge.
	outerPts := func(r mimdProfileRing) [4][3]float64 {
		return [4][3]float64{
			{-r.halfW, r.y, r.hingZ},
			{-r.sideW, r.y, r.backZ},
			{+r.sideW, r.y, r.backZ},
			{+r.halfW, r.y, r.hingZ},
		}
	}
	innerPts := func(r mimdProfileRing) [4][3]float64 {
		iw := math.Max(0.05, r.halfW-wallT)
		isw := math.Max(0.03, r.sideW-wallT*0.85)
		ibz := math.Min(r.hingZ-wallT, r.backZ+wallT)
		return [4][3]float64{
			{-iw, r.y, r.hingZ},
			{-isw, r.y, ibz},
			{+isw, r.y, ibz},
			{+iw, r.y, r.hingZ},
		}
	}

	for i := 0; i < len(rings)-1; i++ {
		o0 := outerPts(rings[i])
		o1 := outerPts(rings[i+1])
		in0 := innerPts(rings[i])
		in1 := innerPts(rings[i+1])

		// Outer side/back facets (CCW looking from outside)
		for k := 0; k < 3; k++ {
			b.addQuad(outerMat, o0[k+1], o0[k], o1[k], o1[k+1], 1.5)
		}
		// Inner cavity walls (CCW looking from inside cavity)
		for k := 0; k < 3; k++ {
			b.addQuad(innerMat, in0[k], in0[k+1], in1[k+1], in1[k], 1.5)
		}
		// Front door-frame jamb thickness (left and right vertical rims at hingeZ)
		b.addQuad(outerMat, o0[0], in0[0], in1[0], o1[0], 2.0) // left jamb (+Z)
		b.addQuad(outerMat, in0[3], o0[3], o1[3], in1[3], 2.0) // right jamb (+Z)
	}

	// Bottom floor (outer bottom & inner cavity floor)
	botO := outerPts(rings[0])
	botI := innerPts(rings[0])
	b.addQuad(outerMat, botO[0], botO[1], botO[2], botO[3], 1.5) // bottom facing -Y
	b.addQuad(innerMat, botI[3], botI[2], botI[1], botI[0], 1.5) // inner floor facing +Y
	// Front floor sill
	b.addQuad(outerMat, botO[0], botO[3], botI[3], botI[0], 1.5)

	// Top cap (outer roof & inner ceiling)
	topO := outerPts(rings[len(rings)-1])
	topI := innerPts(rings[len(rings)-1])
	b.addQuad(outerMat, topO[3], topO[2], topO[1], topO[0], 1.5) // top facing +Y
	b.addQuad(innerMat, topI[0], topI[1], topI[2], topI[3], 1.5) // ceiling facing -Y
}

// addDoorLeaf constructs one hinged coffin door leaf (side=-1 left, side=+1 right)
// in closed local coordinates; caller should setHingeTransform before calling.
func (b *mimdBuilder) addDoorLeaf(outerMat, innerMat string, rings []mimdProfileRing, side float64, wallT float64) {
	if len(rings) < 2 {
		return
	}
	gap := 0.004 // crisp center seam between left & right doors

	// For each ring, build 3 outer points from center seam -> bevel shoulder -> hinge edge
	// and 3 inner points recessed by wallT.
	doorOuter := func(r mimdProfileRing) [3][3]float64 {
		cx := side * gap
		bx := side * math.Max(gap+0.02, r.sideW*0.92)
		ex := side * r.halfW
		return [3][3]float64{
			{cx, r.y, r.front},
			{bx, r.y, r.front},
			{ex, r.y, r.hingZ},
		}
	}
	doorInner := func(r mimdProfileRing) [3][3]float64 {
		cx := side * gap
		bx := side * math.Max(gap+0.015, r.sideW*0.86-wallT*0.4)
		ex := side * math.Max(gap+0.03, r.halfW-wallT)
		fz := math.Max(r.hingZ, r.front-wallT)
		return [3][3]float64{
			{cx, r.y, fz},
			{bx, r.y, fz},
			{ex, r.y, r.hingZ},
		}
	}

	for i := 0; i < len(rings)-1; i++ {
		o0 := doorOuter(rings[i])
		o1 := doorOuter(rings[i+1])
		in0 := doorInner(rings[i])
		in1 := doorInner(rings[i+1])

		if side > 0 {
			// Right door: center(0) -> bevel(1) -> hinge(2) goes along +X
			b.addQuad(outerMat, o0[0], o0[1], o1[1], o1[0], 1.5)
			b.addQuad(outerMat, o0[1], o0[2], o1[2], o1[1], 1.5)
			b.addQuad(innerMat, in0[1], in0[0], in1[0], in1[1], 1.5)
			b.addQuad(innerMat, in0[2], in0[1], in1[1], in1[2], 1.5)
			// Center seam thickness (-X) and hinge edge thickness (-Z/+X)
			b.addQuad(outerMat, in0[0], o0[0], o1[0], in1[0], 2.0)
			b.addQuad(outerMat, o0[2], in0[2], in1[2], o1[2], 2.0)
		} else {
			// Left door: center(0) -> bevel(1) -> hinge(2) goes along -X
			b.addQuad(outerMat, o0[1], o0[0], o1[0], o1[1], 1.5)
			b.addQuad(outerMat, o0[2], o0[1], o1[1], o1[2], 1.5)
			b.addQuad(innerMat, in0[0], in0[1], in1[1], in1[0], 1.5)
			b.addQuad(innerMat, in0[1], in0[2], in1[2], in1[1], 1.5)
			// Center seam thickness (+X) and hinge edge thickness
			b.addQuad(outerMat, o0[0], in0[0], in1[0], o1[0], 2.0)
			b.addQuad(outerMat, in0[2], o0[2], o1[2], in1[2], 2.0)
		}
	}

	// Top and bottom end caps of the door leaf
	botO := doorOuter(rings[0])
	botI := doorInner(rings[0])
	topO := doorOuter(rings[len(rings)-1])
	topI := doorInner(rings[len(rings)-1])
	if side > 0 {
		b.addQuad(outerMat, botO[0], botI[0], botI[1], botO[1], 1.5)
		b.addQuad(outerMat, botO[1], botI[1], botI[2], botO[2], 1.5)
		b.addQuad(outerMat, topO[1], topI[1], topI[0], topO[0], 1.5)
		b.addQuad(outerMat, topO[2], topI[2], topI[1], topO[1], 1.5)
	} else {
		b.addQuad(outerMat, botO[1], botI[1], botI[0], botO[0], 1.5)
		b.addQuad(outerMat, botO[2], botI[2], botI[1], botO[1], 1.5)
		b.addQuad(outerMat, topO[0], topI[0], topI[1], topO[1], 1.5)
		b.addQuad(outerMat, topO[1], topI[1], topI[2], topO[2], 1.5)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Gothic Iron Maiden
// -----------------------------------------------------------------------------

func mimdBuildGothic(b *mimdBuilder, opts mimdOptions, rng *mimdRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	baseH := H * 0.08
	bodyH := H - baseH
	wallT := math.Max(0.032, W*0.045)

	// 1. Clawed iron feet & hexagonal plinth base
	plinthW := W * 0.68
	plinthD := D * 0.88
	b.addBox("dark_iron", 0, baseH*0.75, 0, plinthW, baseH*0.42, plinthD)
	b.addBox("rusted_iron", 0, baseH*0.50, 0, plinthW*1.06, baseH*0.18, plinthD*1.06)

	footOffsets := [4][2]float64{
		{-plinthW * 0.44, +plinthD * 0.40},
		{+plinthW * 0.44, +plinthD * 0.40},
		{-plinthW * 0.44, -plinthD * 0.40},
		{+plinthW * 0.44, -plinthD * 0.40},
	}
	for _, fo := range footOffsets {
		sx := 1.0
		if fo[0] < 0 {
			sx = -1.0
		}
		sz := 1.0
		if fo[1] < 0 {
			sz = -1.0
		}
		// Leg strut + ball knuckle + 3 splayed iron talons
		b.addCylinder("rusted_iron", fo[0], baseH*0.58, fo[1], fo[0]*1.10, baseH*0.18, fo[1]*1.08, W*0.048, W*0.036, 8, true, true)
		b.addSphere("rusted_iron", fo[0]*1.10, baseH*0.18, fo[1]*1.08, W*0.052, baseH*0.18, W*0.052, 6, 8)
		for toe := -1; toe <= 1; toe++ {
			angle := math.Atan2(sz, sx) + float64(toe)*0.42
			tx := fo[0]*1.10 + math.Cos(angle)*W*0.085
			tz := fo[1]*1.08 + math.Sin(angle)*W*0.085
			b.addCylinder("honed_steel", fo[0]*1.10, baseH*0.16, fo[1]*1.08, tx, baseH*0.03, tz, W*0.020, W*0.005, 6, true, true)
		}
	}

	// 2. Classic hexagonal coffin profile rings (ankles -> waist -> broad shoulders -> neck -> crowned head)
	hingeZ := D * 0.06
	backZ := -D * 0.48
	frontZ := D * 0.46
	rings := []mimdProfileRing{
		{y: baseH, halfW: W * 0.30, backZ: backZ * 0.86, hingZ: hingeZ, front: frontZ * 0.80, sideW: W * 0.21},
		{y: baseH + bodyH*0.30, halfW: W * 0.37, backZ: backZ * 0.94, hingZ: hingeZ, front: frontZ * 0.90, sideW: W * 0.26},
		{y: baseH + bodyH*0.64, halfW: W * 0.50, backZ: backZ, hingZ: hingeZ, front: frontZ, sideW: W * 0.35},
		{y: baseH + bodyH*0.77, halfW: W * 0.44, backZ: backZ * 0.94, hingZ: hingeZ, front: frontZ * 0.92, sideW: W * 0.30},
		{y: baseH + bodyH*0.84, halfW: W * 0.27, backZ: backZ * 0.78, hingZ: hingeZ, front: frontZ * 0.78, sideW: W * 0.19},
		{y: baseH + bodyH*0.95, halfW: W * 0.29, backZ: backZ * 0.76, hingZ: hingeZ, front: frontZ * 0.76, sideW: W * 0.20},
		{y: baseH + bodyH*1.00, halfW: W * 0.17, backZ: backZ * 0.50, hingZ: hingeZ, front: frontZ * 0.50, sideW: W * 0.11},
	}

	// Build hollow rear chamber
	b.addHollowChamberBack("rusted_iron", "dark_iron", rings, wallT)

	// Domed iron crown hood & radiating gothic spikes on top
	crownY := baseH + bodyH
	b.addSphere("rusted_iron", 0, crownY-H*0.015, 0, W*0.18, H*0.045, D*0.24, 7, 12)
	b.addCylinder("honed_steel", 0, crownY+H*0.02, 0, 0, crownY+H*0.095, 0, W*0.022, 0, 8, true, false)
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + math.Pi/6.0
		sx := math.Cos(ang) * W * 0.16
		sz := math.Sin(ang) * D * 0.18
		b.addCylinder("honed_steel", sx*0.7, crownY+H*0.005, sz*0.7, sx*1.35, crownY+H*0.055, sz*1.25, W*0.014, 0, 6, true, false)
	}

	// Horizontal forged-iron reinforcing bands & rivets around rear chamber
	bandFracs := []float64{0.16, 0.44, 0.64, 0.80}
	for _, frac := range bandFracs {
		by := baseH + bodyH*frac
		r := mimdSampleRing(rings, by)
		bandH := H * 0.022
		bandT := W * 0.018
		b.addBox("dark_iron", 0, by, r.backZ-bandT*0.4, r.sideW*2.04, bandH, bandT)
		for _, side := range []float64{-1, 1} {
			mx := side * (r.halfW + r.sideW) * 0.5
			mz := (r.hingZ + r.backZ) * 0.5
			dx := side * (r.halfW - r.sideW)
			dz := r.hingZ - r.backZ
			segLen := math.Sqrt(dx*dx + dz*dz)
			yaw := math.Atan2(dx, dz)
			b.addRotBox("dark_iron", mx+side*bandT*0.35, by, mz, bandT, bandH, segLen*1.02, 0, yaw, 0)
			// Dome rivets
			for k := 0; k < 3; k++ {
				t := 0.2 + 0.3*float64(k)
				rx := side * (r.sideW + (r.halfW-r.sideW)*t + bandT*0.7)
				rz := r.backZ + (r.hingZ-r.backZ)*t
				b.addSphere("honed_steel", rx, by, rz, bandT*0.45, bandT*0.45, bandT*0.45, 4, 6)
			}
		}
	}

	// Internal rear chamber spikes
	if opts.Spikes {
		spikeRows := 7
		for row := 0; row < spikeRows; row++ {
			frac := 0.14 + 0.66*float64(row)/float64(spikeRows-1)
			sy := baseH + bodyH*frac
			r := mimdSampleRing(rings, sy)
			backInZ := r.backZ + wallT
			cols := 3
			for c := 0; c < cols; c++ {
				tx := (float64(c)/float64(cols-1) - 0.5) * r.sideW * 1.35
				sLen := D*0.18 + rng.rangeF(-0.015, 0.020)*D
				sRad := W * 0.014
				b.addCylinder("honed_steel", tx, sy, backInZ, tx, sy+rng.rangeF(-0.008, 0.008), backInZ+sLen, sRad, 0, 6, true, false)
			}
		}
	}

	// 3. Bi-parting hinged front doors (left side = -1, right side = +1)
	openAngle := opts.Open * mimdMaxAngle
	hingeYFracs := []float64{0.18, 0.46, 0.72}
	for _, side := range []float64{-1, 1} {
		// Hinge pivot sits at the outer shoulder width at hingeZ so doors clear the jamb cleanly
		pivotX := side * W * 0.50
		b.setHingeTransform(pivotX, hingeZ, side*openAngle)

		// Door leaf shell
		b.addDoorLeaf("rusted_iron", "dark_iron", rings, side, wallT)

		// Vertical center seam reinforcement flange
		b.addBox("dark_iron", side*(0.004+W*0.018), baseH+bodyH*0.48, frontZ*0.92+W*0.010, W*0.032, bodyH*0.86, W*0.020)

		// Heavy strap hinges bolted across the door leaf
		for _, hf := range hingeYFracs {
			hy := baseH + bodyH*hf
			r := mimdSampleRing(rings, hy)
			// Barrel knuckle at hinge edge
			b.addCylinder("dark_iron", side*r.halfW, hy-H*0.028, hingeZ, side*r.halfW, hy+H*0.028, hingeZ, W*0.024, W*0.024, 8, true, true)
			b.addCylinder("honed_steel", side*r.halfW, hy-H*0.036, hingeZ, side*r.halfW, hy+H*0.036, hingeZ, W*0.011, W*0.011, 6, true, true)
			// Tapered iron strap running across front face
			strapW := r.sideW * 0.85
			b.addBox("dark_iron", side*(strapW*0.5+0.015), hy, r.front+W*0.010, strapW, H*0.024, W*0.018)
			// Spear tip finial on strap
			b.addSphere("honed_steel", side*(0.035), hy, r.front+W*0.018, W*0.014, H*0.012, W*0.010, 4, 6)
			// Rivets along strap
			for rv := 0; rv < 3; rv++ {
				rx := side * (0.06 + strapW*0.28*float64(rv))
				b.addSphere("honed_steel", rx, hy, r.front+W*0.020, W*0.009, W*0.009, W*0.008, 4, 6)
			}
		}

		// Sculpted stoic iron mask faceplate split across the upper head of the doors
		maskY := baseH + bodyH*0.905
		rMask := mimdSampleRing(rings, maskY)
		mz := rMask.front + W*0.012
		// Cheekbone / brow plate
		b.addSphere("dark_iron", side*W*0.068, maskY+H*0.004, mz, W*0.065, H*0.048, D*0.065, 6, 8)
		// Stern brow ridge
		b.addRotBox("rusted_iron", side*W*0.060, maskY+H*0.028, mz+D*0.040, W*0.095, H*0.014, D*0.030, 0, -side*0.18, -side*0.10)
		// Recessed eye socket glow / slit
		b.addSphere("emissive_ruby", side*W*0.056, maskY+H*0.012, mz+D*0.042, W*0.020, H*0.008, D*0.018, 5, 8)
		// Aquiline nose half-bridge & stern mouth bar
		b.addBox("honed_steel", side*W*0.014, maskY-H*0.002, mz+D*0.048, W*0.016, H*0.032, D*0.032)
		b.addBox("dark_iron", side*W*0.040, maskY-H*0.026, mz+D*0.038, W*0.055, H*0.009, D*0.022)

		// Interior rows of forged steel spikes protruding inward (-Z) from each door
		if opts.Spikes {
			doorSpikeRows := 8
			for row := 0; row < doorSpikeRows; row++ {
				frac := 0.11 + 0.72*float64(row)/float64(doorSpikeRows-1)
				sy := baseH + bodyH*frac
				r := mimdSampleRing(rings, sy)
				inZ := r.front - wallT
				cols := 2
				if r.sideW > W*0.24 {
					cols = 3
				}
				for c := 0; c < cols; c++ {
					t := (float64(c) + 0.45) / float64(cols)
					sx := side * (0.04 + t*(r.sideW*0.80-0.04))
					sLen := D*0.24 + rng.rangeF(-0.025, 0.030)*D
					sRad := W * 0.015
					// Base flange washer
					b.addCylinder("dark_iron", sx, sy, inZ, sx, sy, inZ-0.012, sRad*1.45, sRad*1.2, 6, true, true)
					// Wicked forged steel spike pointing inward (-Z)
					b.addCylinder("honed_steel", sx, sy, inZ-0.008, sx+rng.rangeF(-0.008, 0.008), sy+rng.rangeF(-0.008, 0.008), inZ-sLen, sRad, 0, 7, true, false)
				}
			}
		}

		// Padlock hasp on right door & staple on left door
		if opts.Chains {
			haspY := baseH + bodyH*0.54
			rHasp := mimdSampleRing(rings, haspY)
			if side > 0 {
				// Hinged iron hasp strap + heavy hanging padlock
				b.addBox("dark_iron", W*0.055, haspY, rHasp.front+W*0.022, W*0.11, H*0.026, W*0.016)
				b.addTorus("honed_steel", W*0.022, haspY-H*0.028, rHasp.front+W*0.036, W*0.026, W*0.008, 10, 6, 2)
				b.addBox("rusted_iron", W*0.022, haspY-H*0.058, rHasp.front+W*0.038, W*0.072, H*0.048, W*0.032)
				b.addBox("dark_iron", W*0.022, haspY-H*0.058, rHasp.front+W*0.054, W*0.014, H*0.022, W*0.008)
			} else {
				// Staple loop on left door
				b.addTorus("honed_steel", -W*0.025, haspY, rHasp.front+W*0.026, W*0.020, W*0.007, 8, 5, 0)
			}
		}

		b.clearTransform()
	}

	// 4. Draped iron flank chains anchored to shoulder rings
	if opts.Chains {
		for _, side := range []float64{-1, 1} {
			rTop := mimdSampleRing(rings, baseH+bodyH*0.64)
			rBot := mimdSampleRing(rings, baseH+bodyH*0.24)
			p0 := [3]float64{side * (rTop.halfW + W*0.02), rTop.y, hingeZ - D*0.14}
			p1 := [3]float64{side * (rBot.halfW + W*0.03), rBot.y, hingeZ - D*0.22}
			b.addTorus("honed_steel", p0[0], p0[1], p0[2], W*0.026, W*0.008, 10, 6, 0)
			b.addTorus("honed_steel", p1[0], p1[1], p1[2], W*0.024, W*0.008, 10, 6, 0)
			sag := H*0.08 + rng.rangeF(-0.015, 0.020)*H
			b.addChain("rusted_iron", p0, p1, sag, 11, W*0.018, W*0.006)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Cathedral Reliquary Coffin
// -----------------------------------------------------------------------------

func mimdBuildReliquary(b *mimdBuilder, opts mimdOptions, rng *mimdRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	plinthH := H * 0.11
	spireH := H * 0.14
	bodyH := H - plinthH - spireH
	wallT := math.Max(0.034, W*0.046)

	// 1. 3-tiered stepped cathedral stone plinth with aged-bronze trim moldings
	tierW := [3]float64{W * 1.16, W * 1.00, W * 0.84}
	tierD := [3]float64{D * 1.18, D * 1.02, D * 0.88}
	tierH := plinthH / 3.0
	for i := 0; i < 3; i++ {
		yc := tierH*float64(i) + tierH*0.5
		b.addBox("crypt_stone", 0, yc, 0, tierW[i], tierH, tierD[i])
		b.addBox("aged_bronze", 0, tierH*float64(i+1)-tierH*0.12, 0, tierW[i]*1.02, tierH*0.16, tierD[i]*1.02)
	}

	// 2. Upright obsidian-slate & crimson-velvet reliquary casket body
	hingeZ := D * 0.06
	backZ := -D * 0.44
	frontZ := D * 0.42
	rings := []mimdProfileRing{
		{y: plinthH, halfW: W * 0.38, backZ: backZ, hingZ: hingeZ, front: frontZ * 0.90, sideW: W * 0.28},
		{y: plinthH + bodyH*0.58, halfW: W * 0.44, backZ: backZ, hingZ: hingeZ, front: frontZ, sideW: W * 0.34},
		{y: plinthH + bodyH*0.76, halfW: W * 0.42, backZ: backZ * 0.96, hingZ: hingeZ, front: frontZ * 0.96, sideW: W * 0.31},
		{y: plinthH + bodyH*0.90, halfW: W * 0.28, backZ: backZ * 0.84, hingZ: hingeZ, front: frontZ * 0.84, sideW: W * 0.20},
		{y: plinthH + bodyH*1.00, halfW: W * 0.08, backZ: backZ * 0.56, hingZ: hingeZ, front: frontZ * 0.56, sideW: W * 0.05},
	}

	b.addHollowChamberBack("obsidian_slate", "crimson_velvet", rings, wallT)

	// Corner gothic buttress pilasters in aged bronze & gilded finials
	for _, side := range []float64{-1, 1} {
		px := side * W * 0.45
		b.addCylinder("aged_bronze", px, plinthH, hingeZ-D*0.04, px, plinthH+bodyH*0.78, hingeZ-D*0.04, W*0.036, W*0.028, 8, true, true)
		b.addCylinder("gilded_gold", px, plinthH+bodyH*0.78, hingeZ-D*0.04, px, plinthH+bodyH*0.92, hingeZ-D*0.04, W*0.032, 0, 8, true, false)
		// Rear pilasters
		rx := side * W * 0.34
		b.addCylinder("aged_bronze", rx, plinthH, backZ-D*0.02, rx, plinthH+bodyH*0.76, backZ-D*0.02, W*0.030, W*0.024, 8, true, true)
		b.addCylinder("gilded_gold", rx, plinthH+bodyH*0.76, backZ-D*0.02, rx, plinthH+bodyH*0.88, backZ-D*0.02, W*0.026, 0, 8, true, false)
	}

	// Pointed trefoil gothic arch crown & filigree spire cross at apex
	apexY := plinthH + bodyH
	b.addCylinder("aged_bronze", 0, apexY-H*0.01, 0, 0, apexY+spireH*0.65, 0, W*0.060, W*0.014, 8, true, true)
	b.addCylinder("gilded_gold", 0, apexY+spireH*0.60, 0, 0, apexY+spireH, 0, W*0.016, 0, 8, true, false)
	// Cathedral crossbars on spire
	b.addBox("gilded_gold", 0, apexY+spireH*0.68, 0, W*0.24, H*0.018, D*0.045)
	b.addSphere("emissive_ruby", 0, apexY+spireH*0.68, D*0.028, W*0.028, W*0.028, D*0.022, 6, 8)
	// Trefoil arch lobes framing the pointed crown
	for _, side := range []float64{-1, 1} {
		b.addTorus("gilded_gold", side*W*0.14, apexY-bodyH*0.14, hingeZ+D*0.04, W*0.095, W*0.014, 12, 6, 2)
		b.addSphere("emissive_ruby", side*W*0.14, apexY-bodyH*0.14, hingeZ+D*0.055, W*0.022, W*0.022, D*0.018, 5, 8)
	}
	b.addTorus("gilded_gold", 0, apexY-bodyH*0.05, hingeZ+D*0.04, W*0.105, W*0.015, 12, 6, 2)

	// Interior rear spikes (gilded/steel reliquary thorns)
	if opts.Spikes {
		for row := 0; row < 6; row++ {
			frac := 0.14 + 0.62*float64(row)/5.0
			sy := plinthH + bodyH*frac
			r := mimdSampleRing(rings, sy)
			backInZ := r.backZ + wallT
			for c := -1; c <= 1; c++ {
				sx := float64(c) * r.sideW * 0.55
				sLen := D*0.16 + rng.rangeF(-0.012, 0.018)*D
				b.addCylinder("gilded_gold", sx, sy, backInZ, sx, sy, backInZ+0.016, W*0.020, W*0.015, 6, true, true)
				b.addCylinder("honed_steel", sx, sy, backInZ+0.012, sx, sy, backInZ+sLen, W*0.012, 0, 6, true, false)
			}
		}
	}

	// 3. Bi-parting obsidian & gilded-filigree doors with ruby jewel clasps
	openAngle := opts.Open * mimdMaxAngle
	for _, side := range []float64{-1, 1} {
		pivotX := side * W * 0.44
		b.setHingeTransform(pivotX, hingeZ, side*openAngle)

		b.addDoorLeaf("obsidian_slate", "crimson_velvet", rings, side, wallT)

		// Gilded filigree vertical frame & gothic ribs
		b.addBox("gilded_gold", side*(0.006+W*0.018), plinthH+bodyH*0.44, frontZ+W*0.008, W*0.028, bodyH*0.84, W*0.018)
		b.addBox("aged_bronze", side*W*0.26, plinthH+bodyH*0.38, frontZ+W*0.006, W*0.022, bodyH*0.72, W*0.014)

		// Diagonal gothic tracery ribs & ruby clasps along the door
		claspFracs := []float64{0.20, 0.44, 0.66}
		for _, cf := range claspFracs {
			cy := plinthH + bodyH*cf
			r := mimdSampleRing(rings, cy)
			// Horizontal filigree rib
			b.addBox("gilded_gold", side*r.sideW*0.48, cy, r.front+W*0.010, r.sideW*0.90, H*0.016, W*0.016)
			// Ornate ruby cabochon clasp near center seam
			b.addSphere("gilded_gold", side*W*0.058, cy, r.front+W*0.018, W*0.034, H*0.022, D*0.022, 5, 8)
			b.addSphere("emissive_ruby", side*W*0.058, cy, r.front+W*0.028, W*0.022, H*0.014, D*0.016, 6, 8)
			// Brass barrel hinge at outer edge
			b.addCylinder("aged_bronze", side*r.halfW, cy-H*0.022, hingeZ, side*r.halfW, cy+H*0.022, hingeZ, W*0.020, W*0.020, 8, true, true)
		}

		// Pointed lancet filigree arch rib on upper door leaf
		b.addRotBox("gilded_gold", side*W*0.14, plinthH+bodyH*0.80, frontZ*0.88+W*0.010, W*0.018, bodyH*0.20, W*0.016, 0, 0, side*0.46)

		// Interior door spikes
		if opts.Spikes {
			for row := 0; row < 7; row++ {
				frac := 0.12 + 0.64*float64(row)/6.0
				sy := plinthH + bodyH*frac
				r := mimdSampleRing(rings, sy)
				inZ := r.front - wallT
				for c := 0; c < 2; c++ {
					sx := side * (0.05 + float64(c)*r.sideW*0.46)
					sLen := D*0.21 + rng.rangeF(-0.02, 0.025)*D
					b.addCylinder("gilded_gold", sx, sy, inZ, sx, sy, inZ-0.014, W*0.018, W*0.012, 6, true, true)
					b.addCylinder("honed_steel", sx, sy, inZ-0.010, sx, sy, inZ-sLen, W*0.011, 0, 6, true, false)
				}
			}
		}

		b.clearTransform()
	}

	// 4. Ornate gilded bronze chains draped along the flanks
	if opts.Chains {
		for _, side := range []float64{-1, 1} {
			p0 := [3]float64{side * W * 0.47, plinthH + bodyH*0.72, hingeZ - D*0.06}
			p1 := [3]float64{side * W * 0.45, plinthH + bodyH*0.26, hingeZ - D*0.14}
			b.addTorus("gilded_gold", p0[0], p0[1], p0[2], W*0.024, W*0.007, 10, 6, 0)
			b.addTorus("gilded_gold", p1[0], p1[1], p1[2], W*0.024, W*0.007, 10, 6, 0)
			b.addChain("aged_bronze", p0, p1, H*0.075+rng.rangeF(-0.01, 0.015)*H, 10, W*0.016, W*0.0055)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Weathered Carved-Stone Crypt Standing Sarcophagus
// -----------------------------------------------------------------------------

func mimdBuildCrypt(b *mimdBuilder, opts mimdOptions, rng *mimdRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	baseH := H * 0.12
	capH := H * 0.13
	bodyH := H - baseH - capH
	wallT := math.Max(0.055, W*0.075)

	// 1. Massive carved-stone tomb pedestal with forged iron corner cramps
	b.addBox("dark_stone", 0, baseH*0.30, 0, W*1.16, baseH*0.60, D*1.16)
	b.addBox("crypt_stone", 0, baseH*0.80, 0, W*1.02, baseH*0.40, D*1.04)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.addBox("rusted_iron", sx*W*0.51, baseH*0.78, sz*D*0.52, W*0.08, baseH*0.18, D*0.06)
		}
	}

	// 2. Monolithic standing stone sarcophagus body
	hingeZ := D * 0.08
	backZ := -D * 0.46
	frontZ := D * 0.40
	rings := []mimdProfileRing{
		{y: baseH, halfW: W * 0.44, backZ: backZ, hingZ: hingeZ, front: frontZ, sideW: W * 0.38},
		{y: baseH + bodyH*0.55, halfW: W * 0.46, backZ: backZ, hingZ: hingeZ, front: frontZ, sideW: W * 0.40},
		{y: baseH + bodyH*1.00, halfW: W * 0.44, backZ: backZ, hingZ: hingeZ, front: frontZ, sideW: W * 0.38},
	}

	b.addHollowChamberBack("crypt_stone", "dark_stone", rings, wallT)

	// Stepped stone cornice entablature & triangular pediment gable cap
	corniceY := baseH + bodyH
	b.addBox("dark_stone", 0, corniceY+capH*0.18, -D*0.03, W*1.06, capH*0.36, D*1.04)
	b.addBox("crypt_stone", 0, corniceY+capH*0.46, -D*0.03, W*1.12, capH*0.24, D*1.10)
	// Pediment gable roof (two pitched stone slopes + central ridge capstone)
	b.addRotBox("crypt_stone", -W*0.26, corniceY+capH*0.74, -D*0.03, W*0.58, capH*0.22, D*1.02, 0, 0, +0.34)
	b.addRotBox("crypt_stone", +W*0.26, corniceY+capH*0.74, -D*0.03, W*0.58, capH*0.22, D*1.02, 0, 0, -0.34)
	b.addBox("dark_stone", 0, corniceY+capH*0.92, -D*0.03, W*0.16, capH*0.18, D*1.06)

	// Carved side stone pilasters
	for _, side := range []float64{-1, 1} {
		b.addBox("dark_stone", side*W*0.47, baseH+bodyH*0.50, -D*0.18, W*0.06, bodyH*0.96, D*0.14)
	}

	// Interior rear tomb-ward spikes
	if opts.Spikes {
		for row := 0; row < 5; row++ {
			frac := 0.16 + 0.68*float64(row)/4.0
			sy := baseH + bodyH*frac
			backInZ := backZ + wallT
			// Iron backing strip
			b.addBox("rusted_iron", 0, sy, backInZ+0.010, W*0.58, H*0.022, 0.018)
			for c := -1; c <= 1; c++ {
				sx := float64(c) * W * 0.20
				sLen := D*0.19 + rng.rangeF(-0.015, 0.020)*D
				b.addCylinder("honed_steel", sx, sy, backInZ+0.016, sx, sy, backInZ+sLen, W*0.016, 0, 6, true, false)
			}
		}
	}

	// 3. Heavy hinged iron-bound stone slab doors with carved skeletal relief
	openAngle := opts.Open * mimdMaxAngle
	for _, side := range []float64{-1, 1} {
		pivotX := side * W * 0.46
		b.setHingeTransform(pivotX, hingeZ, side*openAngle)

		b.addDoorLeaf("crypt_stone", "dark_stone", rings, side, wallT)

		// Heavy forged-iron perimeter bindings & cross straps
		b.addBox("rusted_iron", side*W*0.22, baseH+bodyH*0.06, frontZ+W*0.012, W*0.42, H*0.036, W*0.022)
		b.addBox("rusted_iron", side*W*0.22, baseH+bodyH*0.94, frontZ+W*0.012, W*0.42, H*0.036, W*0.022)
		b.addBox("rusted_iron", side*W*0.22, baseH+bodyH*0.50, frontZ+W*0.012, W*0.42, H*0.032, W*0.020)
		// Massive iron hinges on outer slab edges
		for _, hf := range []float64{0.18, 0.50, 0.82} {
			hy := baseH + bodyH*hf
			b.addCylinder("rusted_iron", side*W*0.45, hy-H*0.034, hingeZ, side*W*0.45, hy+H*0.034, hingeZ, W*0.028, W*0.028, 8, true, true)
			b.addCylinder("honed_steel", side*W*0.45, hy-H*0.044, hingeZ, side*W*0.45, hy+H*0.044, hingeZ, W*0.012, W*0.012, 6, true, true)
		}

		// Carved skeletal relief across the front slab doors (split cleanly at midline)
		relZ := frontZ + W*0.016
		// Skull half-cranium & jaw at upper torso
		skullY := baseH + bodyH*0.76
		b.addSphere("carved_bone", side*W*0.062, skullY+H*0.024, relZ, W*0.070, H*0.052, D*0.045, 6, 8)
		b.addBox("carved_bone", side*W*0.046, skullY-H*0.026, relZ+D*0.008, W*0.065, H*0.030, D*0.036)
		// Hollow eye socket recess
		b.addSphere("dark_stone", side*W*0.054, skullY+H*0.016, relZ+D*0.034, W*0.022, H*0.018, D*0.018, 5, 6)
		// Ribcage chevrons down middle torso
		for rib := 0; rib < 4; rib++ {
			ry := baseH + bodyH*(0.62-0.065*float64(rib))
			ribW := W * (0.17 - 0.015*float64(rib))
			b.addRotBox("carved_bone", side*(ribW*0.52+0.012), ry, relZ+D*0.012, ribW, H*0.018, D*0.028, 0, 0, -side*0.18)
		}
		// Crossed funerary femur / sword relief on lower slab
		b.addRotBox("carved_bone", side*W*0.14, baseH+bodyH*0.24, relZ+D*0.012, W*0.26, H*0.022, D*0.026, 0, 0, side*0.62)
		b.addSphere("carved_bone", side*W*0.24, baseH+bodyH*0.30, relZ+D*0.016, W*0.026, H*0.018, D*0.022, 5, 6)

		// Interior iron spikes bolted to stone door slabs
		if opts.Spikes {
			for row := 0; row < 6; row++ {
				frac := 0.14 + 0.72*float64(row)/5.0
				sy := baseH + bodyH*frac
				inZ := frontZ - wallT
				b.addBox("rusted_iron", side*W*0.20, sy, inZ-0.008, W*0.32, H*0.020, 0.014)
				for c := 0; c < 2; c++ {
					sx := side * (0.08 + float64(c)*W*0.18)
					sLen := D*0.22 + rng.rangeF(-0.02, 0.025)*D
					b.addCylinder("honed_steel", sx, sy, inZ-0.012, sx, sy, inZ-sLen, W*0.015, 0, 6, true, false)
				}
			}
		}

		b.clearTransform()
	}

	// 4. Flickering wrought-iron candle sconces on left & right flanks
	if opts.Chains {
		for _, side := range []float64{-1, 1} {
			sconceY := baseH + bodyH*0.68
			wallX := side * W * 0.47
			armX := side * (W*0.47 + W*0.16)
			sconceZ := hingeZ - D*0.04
			// Wall backplate & curved wrought-iron bracket arm
			b.addBox("rusted_iron", wallX, sconceY, sconceZ, W*0.03, H*0.14, D*0.08)
			b.addCylinder("rusted_iron", wallX, sconceY-H*0.03, sconceZ, armX, sconceY+H*0.01, sconceZ, W*0.014, W*0.011, 6, true, true)
			// Drip cup dish
			b.addCylinder("rusted_iron", armX, sconceY+H*0.005, sconceZ, armX, sconceY+H*0.025, sconceZ, W*0.032, W*0.048, 10, true, true)
			// Dripping tallow candle + emissive flickering flame
			candleH := H*0.085 + rng.rangeF(-0.012, 0.016)*H
			b.addCylinder("candle_wax", armX, sconceY+H*0.024, sconceZ, armX, sconceY+H*0.024+candleH, sconceZ, W*0.024, W*0.020, 10, true, true)
			flameY := sconceY + H*0.024 + candleH + H*0.022
			b.addSphere("emissive_flame", armX, flameY, sconceZ, W*0.016, H*0.026, W*0.016, 6, 8)
		}
	}
}

func mimdSampleRing(rings []mimdProfileRing, y float64) mimdProfileRing {
	if y <= rings[0].y {
		return rings[0]
	}
	last := rings[len(rings)-1]
	if y >= last.y {
		return last
	}
	for i := 0; i < len(rings)-1; i++ {
		r0, r1 := rings[i], rings[i+1]
		if y >= r0.y && y <= r1.y {
			t := (y - r0.y) / math.Max(1e-9, r1.y-r0.y)
			return mimdProfileRing{
				y:     y,
				halfW: r0.halfW + (r1.halfW-r0.halfW)*t,
				backZ: r0.backZ + (r1.backZ-r0.backZ)*t,
				hingZ: r0.hingZ + (r1.hingZ-r0.hingZ)*t,
				front: r0.front + (r1.front-r0.front)*t,
				sideW: r0.sideW + (r1.sideW-r0.sideW)*t,
			}
		}
	}
	return last
}

// -----------------------------------------------------------------------------
// Build & Export GLB
// -----------------------------------------------------------------------------

func mimdBuild(opts mimdOptions) (*scenemodel.Built, mimdReport, error) {
	if !mimdValidStyle(opts.Style) {
		return nil, mimdReport{}, fmt.Errorf("gen mesh ironmaiden: invalid style %q", opts.Style)
	}

	b := mimdNewBuilder()
	rng := mimdNewRNG(opts.Seed)

	switch opts.Style {
	case "gothic":
		mimdBuildGothic(b, opts, rng)
	case "reliquary":
		mimdBuildReliquary(b, opts, rng)
	case "crypt":
		mimdBuildCrypt(b, opts, rng)
	}

	// Ground geometry cleanly at y = 0.
	minY := math.Inf(1)
	for _, name := range b.matOrder {
		sub := b.subs[name]
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	yOff := float32(minY)
	for _, name := range b.matOrder {
		sub := b.subs[name]
		for i := range sub.positions {
			sub.positions[i].Y -= yOff
		}
	}

	parts := make([]scenemodel.Part, 0, len(b.matOrder))
	matNames := make([]string, 0, len(b.matOrder))
	for _, name := range b.matOrder {
		sub := b.subs[name]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		spec := b.specs[name]
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: name,
			BaseColor: math3d.Vec4{
				X: spec.color[0],
				Y: spec.color[1],
				Z: spec.color[2],
				W: 1,
			},
			Emissive: math3d.Vec3{
				X: spec.emissive[0],
				Y: spec.emissive[1],
				Z: spec.emissive[2],
			},
			Roughness: spec.roughness,
			Metallic:  spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("iron_maiden")
	if err := root.AddChild(node); err != nil {
		return nil, mimdReport{}, fmt.Errorf("gen mesh ironmaiden: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"iron_maiden": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "iron_maiden",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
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

	rep := mimdReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Open:      opts.Open,
		Spikes:    opts.Spikes,
		Chains:    opts.Chains,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mimdCleanVec3(bMin),
		BoundsMax: mimdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mimdCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mimdWriteGLB(outPath string, opts mimdOptions) (mimdReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mimdReport{}, errors.New("gen mesh ironmaiden: output path is required")
	}

	built, rep, err := mimdBuild(opts)
	if err != nil {
		return mimdReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mimdReport{}, fmt.Errorf("gen mesh ironmaiden: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mimdReport{}, fmt.Errorf("gen mesh ironmaiden: mkdir: %w", err)
	}
	if err := mimdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mimdReport{}, fmt.Errorf("gen mesh ironmaiden: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mimdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshironmaiden-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}
