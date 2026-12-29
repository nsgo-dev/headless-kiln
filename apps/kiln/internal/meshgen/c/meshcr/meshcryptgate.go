package meshcr

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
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
	mcpgDefaultStyle  = "cemetery"
	mcpgDefaultWidth  = 4.8
	mcpgDefaultDepth  = 1.6
	mcpgDefaultHeight = 4.6
	mcpgDefaultOpen   = 0.0
	mcpgDefaultSeed   = int64(1)
)

var MeshcryptgateCommand = &clikit.Command{
	Name:    "meshcryptgate",
	Summary: "Generate a procedural Gothic cemetery wrought-iron crypt gate, catacomb mausoleum door, or Victorian estate gate GLB",
	Define:  mcpgDefine,
}

type mcpgOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Seed   int64
}

type mcpgReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        float64    `json:"open"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mcpgResult struct {
	clikit.Result
	mcpgReport
}

func mcpgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcpgDefaultStyle, "crypt gate `style`: cemetery, mausoleum, or iron; kiln gen mesh mausoleum is the full version of mausoleum")
	fs.Float64Var(&width, "width", mcpgDefaultWidth, "overall gate span in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", mcpgDefaultDepth, "gate structure depth in `metres` (> 0)")
	fs.Float64Var(&height, "height", mcpgDefaultHeight, "overall gate height in `metres` (> 0)")
	fs.Float64Var(&open, "open", mcpgDefaultOpen, "twin gate leaf opening `factor` in [0, 1] (0 = closed, 1 = swung open)")
	fs.Int64Var(&seed, "seed", mcpgDefaultSeed, "deterministic weathering and detail `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cryptgate takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cryptgate needs -o <output.glb>")
		}
		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "cemetery", "mausoleum", "iron":
		default:
			return clikit.Usagef("-style must be cemetery, mausoleum, or iron, got %q", style)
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
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", open)
		}

		opts := mcpgOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Seed:   seed,
		}

		rep, err := mcpgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcpgResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcryptgate"},
			mcpgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s crypt gate, %.3gm x %.3gm x %.3gm, open=%.2f, %d mats, %d verts, %d tris)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open,
				rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mcpgMatID int

const (
	mcpgMatLimestone mcpgMatID = iota
	mcpgMatBasalt
	mcpgMatIron
	mcpgMatBronze
	mcpgMatMoss
	mcpgMatFlame
	mcpgMatCount
)

type mcpgMatSpec struct {
	name      string
	color     math3d.Vec4
	roughness float64
	metallic  float64
	emissive  math3d.Vec3
}

func mcpgMaterials() [mcpgMatCount]mcpgMatSpec {
	return [mcpgMatCount]mcpgMatSpec{
		mcpgMatLimestone: {
			name:      "weathered_limestone",
			color:     math3d.Vec4{X: 0.44, Y: 0.43, Z: 0.40, W: 1},
			roughness: 0.88,
			metallic:  0.02,
		},
		mcpgMatBasalt: {
			name:      "dark_basalt",
			color:     math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1},
			roughness: 0.84,
			metallic:  0.05,
		},
		mcpgMatIron: {
			name:      "wrought_iron",
			color:     math3d.Vec4{X: 0.09, Y: 0.095, Z: 0.105, W: 1},
			roughness: 0.46,
			metallic:  0.88,
		},
		mcpgMatBronze: {
			name:      "patinated_bronze",
			color:     math3d.Vec4{X: 0.34, Y: 0.39, Z: 0.29, W: 1},
			roughness: 0.38,
			metallic:  0.84,
		},
		mcpgMatMoss: {
			name:      "crypt_moss",
			color:     math3d.Vec4{X: 0.18, Y: 0.27, Z: 0.13, W: 1},
			roughness: 0.95,
			metallic:  0.0,
		},
		mcpgMatFlame: {
			name:      "lantern_flame",
			color:     math3d.Vec4{X: 1.0, Y: 0.76, Z: 0.34, W: 1},
			roughness: 0.22,
			metallic:  0.0,
			emissive:  math3d.Vec3{X: 3.1, Y: 1.75, Z: 0.52},
		},
	}
}

type mcpgVec3 struct {
	X, Y, Z float64
}

func mcpgV(x, y, z float64) mcpgVec3 { return mcpgVec3{X: x, Y: y, Z: z} }

func mcpgAdd(a, b mcpgVec3) mcpgVec3 { return mcpgVec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func mcpgSub(a, b mcpgVec3) mcpgVec3 { return mcpgVec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func mcpgMul(a mcpgVec3, s float64) mcpgVec3 {
	return mcpgVec3{a.X * s, a.Y * s, a.Z * s}
}
func mcpgDot(a, b mcpgVec3) float64 { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func mcpgCross(a, b mcpgVec3) mcpgVec3 {
	return mcpgVec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}
func mcpgLen(a mcpgVec3) float64 { return math.Sqrt(mcpgDot(a, a)) }
func mcpgNorm(a mcpgVec3) mcpgVec3 {
	l := mcpgLen(a)
	if l < 1e-9 {
		return mcpgVec3{0, 1, 0}
	}
	return mcpgMul(a, 1.0/l)
}

func mcpgRotY(p, pivot mcpgVec3, angle float64) mcpgVec3 {
	if math.Abs(angle) < 1e-9 {
		return p
	}
	dx := p.X - pivot.X
	dz := p.Z - pivot.Z
	c := math.Cos(angle)
	s := math.Sin(angle)
	return mcpgVec3{
		X: pivot.X + dx*c + dz*s,
		Y: p.Y,
		Z: pivot.Z - dx*s + dz*c,
	}
}

type mcpgTransform struct {
	active bool
	pivot  mcpgVec3
	yaw    float64
}

func (t mcpgTransform) applyPoint(p mcpgVec3) mcpgVec3 {
	if !t.active {
		return p
	}
	return mcpgRotY(p, t.pivot, t.yaw)
}

func (t mcpgTransform) applyNormal(n mcpgVec3) mcpgVec3 {
	if !t.active {
		return mcpgNorm(n)
	}
	c := math.Cos(t.yaw)
	s := math.Sin(t.yaw)
	return mcpgNorm(mcpgVec3{
		X: n.X*c + n.Z*s,
		Y: n.Y,
		Z: -n.X*s + n.Z*c,
	})
}

type mcpgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mcpgSceneBuilder struct {
	sub [mcpgMatCount]mcpgSubmesh
	xf  mcpgTransform
	rng *rand.Rand
}

func mcpgNewBuilder(seed int64) *mcpgSceneBuilder {
	return &mcpgSceneBuilder{
		rng: rand.New(rand.NewSource(seed*7919 + 17)),
	}
}

func (b *mcpgSceneBuilder) withLeafPivot(pivot mcpgVec3, yaw float64, fn func()) {
	prev := b.xf
	b.xf = mcpgTransform{active: true, pivot: pivot, yaw: yaw}
	fn()
	b.xf = prev
}

func (b *mcpgSceneBuilder) addVertex(mat mcpgMatID, pos, norm mcpgVec3, u, v float64) uint32 {
	tp := b.xf.applyPoint(pos)
	tn := b.xf.applyNormal(norm)
	sm := &b.sub[mat]
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(tp.X), Y: float32(tp.Y), Z: float32(tp.Z)})
	sm.normals = append(sm.normals, math3d.Vec3{X: float32(tn.X), Y: float32(tn.Y), Z: float32(tn.Z)})
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mcpgSceneBuilder) addTri(mat mcpgMatID, i0, i1, i2 uint32) {
	sm := &b.sub[mat]
	sm.indices = append(sm.indices, i0, i1, i2)
}

func (b *mcpgSceneBuilder) addQuad(mat mcpgMatID, p0, p1, p2, p3 mcpgVec3, uScale, vScale float64) {
	e1 := mcpgSub(p1, p0)
	e2 := mcpgSub(p2, p0)
	n := mcpgNorm(mcpgCross(e1, e2))
	i0 := b.addVertex(mat, p0, n, 0, 0)
	i1 := b.addVertex(mat, p1, n, uScale, 0)
	i2 := b.addVertex(mat, p2, n, uScale, vScale)
	i3 := b.addVertex(mat, p3, n, 0, vScale)
	b.addTri(mat, i0, i1, i2)
	b.addTri(mat, i0, i2, i3)
}

func (b *mcpgSceneBuilder) addBox(mat mcpgMatID, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	b.addQuad(mat, mcpgV(x0, y0, z1), mcpgV(x1, y0, z1), mcpgV(x1, y1, z1), mcpgV(x0, y1, z1), sx, sy)
	// -Z back
	b.addQuad(mat, mcpgV(x1, y0, z0), mcpgV(x0, y0, z0), mcpgV(x0, y1, z0), mcpgV(x1, y1, z0), sx, sy)
	// +X right
	b.addQuad(mat, mcpgV(x1, y0, z1), mcpgV(x1, y0, z0), mcpgV(x1, y1, z0), mcpgV(x1, y1, z1), sz, sy)
	// -X left
	b.addQuad(mat, mcpgV(x0, y0, z0), mcpgV(x0, y0, z1), mcpgV(x0, y1, z1), mcpgV(x0, y1, z0), sz, sy)
	// +Y top
	b.addQuad(mat, mcpgV(x0, y1, z1), mcpgV(x1, y1, z1), mcpgV(x1, y1, z0), mcpgV(x0, y1, z0), sx, sz)
	// -Y bottom
	b.addQuad(mat, mcpgV(x0, y0, z0), mcpgV(x1, y0, z0), mcpgV(x1, y0, z1), mcpgV(x0, y0, z1), sx, sz)
}

func (b *mcpgSceneBuilder) addOrientedBox(mat mcpgMatID, center, ax, ay, az mcpgVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	ux := mcpgMul(mcpgNorm(ax), sx*0.5)
	uy := mcpgMul(mcpgNorm(ay), sy*0.5)
	uz := mcpgMul(mcpgNorm(az), sz*0.5)

	pt := func(ix, iy, iz float64) mcpgVec3 {
		return mcpgAdd(center, mcpgAdd(mcpgMul(ux, ix), mcpgAdd(mcpgMul(uy, iy), mcpgMul(uz, iz))))
	}
	// +Z
	b.addQuad(mat, pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), sx, sy)
	// -Z
	b.addQuad(mat, pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), sx, sy)
	// +X
	b.addQuad(mat, pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), sz, sy)
	// -X
	b.addQuad(mat, pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), sz, sy)
	// +Y
	b.addQuad(mat, pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), sx, sz)
	// -Y
	b.addQuad(mat, pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), sx, sz)
}

func mcpgBasisFromAxis(axis mcpgVec3) (mcpgVec3, mcpgVec3, mcpgVec3) {
	y := mcpgNorm(axis)
	ref := mcpgV(0, 1, 0)
	if math.Abs(mcpgDot(y, ref)) > 0.92 {
		ref = mcpgV(1, 0, 0)
	}
	x := mcpgNorm(mcpgCross(ref, y))
	z := mcpgNorm(mcpgCross(y, x))
	return x, y, z
}

func (b *mcpgSceneBuilder) addCylinder(mat mcpgMatID, p0, p1 mcpgVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dir := mcpgSub(p1, p0)
	h := mcpgLen(dir)
	if h < 1e-6 {
		return
	}
	ux, uy, uz := mcpgBasisFromAxis(dir)
	dr := r0 - r1
	slopeLen := math.Sqrt(h*h + dr*dr)
	ny := dr / slopeLen
	nr := h / slopeLen

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mcpgAdd(mcpgMul(ux, ca), mcpgMul(uz, sa))
		n := mcpgNorm(mcpgAdd(mcpgMul(radial, nr), mcpgMul(uy, ny)))
		v0 := mcpgAdd(p0, mcpgMul(radial, r0))
		v1 := mcpgAdd(p1, mcpgMul(radial, r1))
		ring0[i] = b.addVertex(mat, v0, n, u, 0)
		ring1[i] = b.addVertex(mat, v1, n, u, h)
	}
	for i := 0; i < segs; i++ {
		b.addTri(mat, ring0[i], ring0[i+1], ring1[i+1])
		b.addTri(mat, ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mcpgMul(uy, -1)
		cIdx := b.addVertex(mat, p0, n0, 0.5, 0.5)
		pts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mcpgAdd(mcpgMul(ux, ca), mcpgMul(uz, sa))
			pts[i] = b.addVertex(mat, mcpgAdd(p0, mcpgMul(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(mat, cIdx, pts[i+1], pts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := uy
		cIdx := b.addVertex(mat, p1, n1, 0.5, 0.5)
		pts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mcpgAdd(mcpgMul(ux, ca), mcpgMul(uz, sa))
			pts[i] = b.addVertex(mat, mcpgAdd(p1, mcpgMul(radial, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(mat, cIdx, pts[i], pts[i+1])
		}
	}
}

func (b *mcpgSceneBuilder) addBeam(mat mcpgMatID, p0, p1 mcpgVec3, thickness, depth float64) {
	dir := mcpgSub(p1, p0)
	length := mcpgLen(dir)
	if length < 1e-6 {
		return
	}
	mid := mcpgMul(mcpgAdd(p0, p1), 0.5)
	ux, uy, uz := mcpgBasisFromAxis(dir)
	b.addOrientedBox(mat, mid, ux, uy, uz, thickness, length, depth)
}

func (b *mcpgSceneBuilder) addSphere(mat mcpgMatID, center mcpgVec3, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	grid := make([][]uint32, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		v := float64(lat) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, lonSegs+1)
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			px := sp * ct
			py := cp
			pz := sp * st
			pos := mcpgV(center.X+px*rx, center.Y+py*ry, center.Z+pz*rz)
			norm := mcpgNorm(mcpgV(px/math.Max(rx, 1e-5), py/math.Max(ry, 1e-5), pz/math.Max(rz, 1e-5)))
			row[lon] = b.addVertex(mat, pos, norm, u, v)
		}
		grid[lat] = row
	}
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			a := grid[lat][lon]
			c := grid[lat][lon+1]
			d := grid[lat+1][lon+1]
			e := grid[lat+1][lon]
			b.addTri(mat, a, d, c)
			b.addTri(mat, a, e, d)
		}
	}
}

func (b *mcpgSceneBuilder) addLathe(mat mcpgMatID, origin mcpgVec3, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for i := 0; i < len(profile)-1; i++ {
		r0, y0 := profile[i][0], profile[i][1]
		r1, y1 := profile[i+1][0], profile[i+1][1]
		p0 := mcpgV(origin.X, origin.Y+y0, origin.Z)
		p1 := mcpgV(origin.X, origin.Y+y1, origin.Z)
		b.addCylinder(mat, p0, p1, r0, r1, segs, i == 0 && r0 > 1e-5, i == len(profile)-2 && r1 > 1e-5)
	}
}

// addTorusArcXY sweeps a circular tube in the XY plane around center (normal along Z).
func (b *mcpgSceneBuilder) addTorusArcXY(mat mcpgMatID, center mcpgVec3, majorR, minorR, startAng, endAng float64, majorSegs, minorSegs int) {
	if majorSegs < 3 {
		majorSegs = 3
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	rings := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		ang := startAng + (endAng-startAng)*u
		ca, sa := math.Cos(ang), math.Sin(ang)
		ringCenter := mcpgV(center.X+majorR*ca, center.Y+majorR*sa, center.Z)
		radial := mcpgV(ca, sa, 0)
		binorm := mcpgV(0, 0, 1)

		ring := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mcpgNorm(mcpgAdd(mcpgMul(radial, cp), mcpgMul(binorm, sp)))
			pos := mcpgAdd(ringCenter, mcpgMul(n, minorR))
			ring[j] = b.addVertex(mat, pos, n, u, v)
		}
		rings[i] = ring
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := rings[i][j]
			c := rings[i+1][j]
			d := rings[i+1][j+1]
			e := rings[i][j+1]
			b.addTri(mat, a, c, d)
			b.addTri(mat, a, d, e)
		}
	}
}

func (b *mcpgSceneBuilder) addSpearTip(mat mcpgMatID, base mcpgVec3, r, h float64) {
	b.addCylinder(mat, base, mcpgV(base.X, base.Y+h*0.25, base.Z), r*0.75, r*1.35, 6, true, false)
	b.addCylinder(mat, mcpgV(base.X, base.Y+h*0.25, base.Z), mcpgV(base.X, base.Y+h, base.Z), r*1.35, 0.002, 4, false, true)
}

func (b *mcpgSceneBuilder) addMossCluster(center mcpgVec3, scale float64, count int) {
	for i := 0; i < count; i++ {
		ox := (b.rng.Float64()*2 - 1) * scale * 0.9
		oz := (b.rng.Float64()*2 - 1) * scale * 0.9
		rx := scale * (0.35 + 0.35*b.rng.Float64())
		ry := scale * (0.14 + 0.14*b.rng.Float64())
		rz := scale * (0.35 + 0.35*b.rng.Float64())
		b.addSphere(mcpgMatMoss, mcpgV(center.X+ox, center.Y+ry*0.45, center.Z+oz), rx, ry, rz, 5, 7)
	}
}

func (b *mcpgSceneBuilder) addLanternFlame(center mcpgVec3, r, h float64) {
	// Outer warm amber flame teardrop + inner bright core
	b.addSphere(mcpgMatFlame, mcpgV(center.X, center.Y+h*0.28, center.Z), r, h*0.34, r, 6, 8)
	b.addCylinder(mcpgMatFlame, mcpgV(center.X, center.Y+h*0.32, center.Z), mcpgV(center.X, center.Y+h, center.Z), r*0.85, 0.004, 7, false, true)
}

func (b *mcpgSceneBuilder) addQuatrefoil(mat mcpgMatID, center mcpgVec3, radius, tubeR float64) {
	b.addTorusArcXY(mat, center, radius, tubeR, 0, 2*math.Pi, 16, 6)
	lobeR := radius * 0.44
	offset := radius * 0.42
	for k := 0; k < 4; k++ {
		ang := float64(k) * math.Pi * 0.5
		lc := mcpgV(center.X+math.Cos(ang)*offset, center.Y+math.Sin(ang)*offset, center.Z)
		b.addTorusArcXY(mat, lc, lobeR, tubeR*0.85, 0, 2*math.Pi, 12, 5)
	}
}

func (b *mcpgSceneBuilder) addGothicCross(mat mcpgMatID, center mcpgVec3, size, thickness float64) {
	b.addBox(mat, center.X, center.Y, center.Z, thickness, size, thickness)
	b.addBox(mat, center.X, center.Y+size*0.16, center.Z, size*0.68, thickness, thickness)
	// Trefoil end buds
	budR := thickness * 0.72
	b.addSphere(mat, mcpgV(center.X, center.Y+size*0.52, center.Z), budR, budR, budR, 5, 6)
	b.addSphere(mat, mcpgV(center.X-size*0.36, center.Y+size*0.16, center.Z), budR, budR, budR, 5, 6)
	b.addSphere(mat, mcpgV(center.X+size*0.36, center.Y+size*0.16, center.Z), budR, budR, budR, 5, 6)
}

func (b *mcpgSceneBuilder) addStonePierLantern(center mcpgVec3, width, height float64) {
	// Turned stone urn pedestal
	urnProf := [][2]float64{
		{width * 0.42, 0.0},
		{width * 0.34, height * 0.08},
		{width * 0.22, height * 0.18},
		{width * 0.36, height * 0.32},
		{width * 0.32, height * 0.42},
		{width * 0.26, height * 0.46},
	}
	b.addLathe(mcpgMatLimestone, center, urnProf, 10)

	// Bronze collar
	collarY := center.Y + height*0.46
	b.addCylinder(mcpgMatBronze, mcpgV(center.X, collarY, center.Z), mcpgV(center.X, collarY+height*0.05, center.Z), width*0.28, width*0.30, 8, true, true)

	// Wrought-iron lantern cage (4 corner posts + top/bottom frames)
	cageBot := collarY + height*0.05
	cageTop := center.Y + height*0.80
	cageR := width * 0.27
	b.addBox(mcpgMatIron, center.X, cageBot, center.Z, cageR*2.05, height*0.04, cageR*2.05)
	b.addBox(mcpgMatIron, center.X, cageTop, center.Z, cageR*2.25, height*0.04, cageR*2.25)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := mcpgV(center.X+sx*cageR*0.88, cageBot, center.Z+sz*cageR*0.88)
			p1 := mcpgV(center.X+sx*cageR*1.02, cageTop, center.Z+sz*cageR*1.02)
			b.addCylinder(mcpgMatIron, p0, p1, width*0.032, width*0.032, 6, true, true)
		}
	}

	// Emissive lantern flame inside cage
	b.addLanternFlame(mcpgV(center.X, cageBot+height*0.04, center.Z), width*0.12, (cageTop-cageBot)*0.72)

	// Pyramidal iron roof & bronze finial spike
	b.addCylinder(mcpgMatIron, mcpgV(center.X, cageTop+height*0.02, center.Z), mcpgV(center.X, center.Y+height*0.93, center.Z), cageR*1.48, width*0.04, 4, true, true)
	b.addCylinder(mcpgMatBronze, mcpgV(center.X, center.Y+height*0.92, center.Z), mcpgV(center.X, center.Y+height, center.Z), width*0.045, 0.004, 6, true, true)
}

func (b *mcpgSceneBuilder) addSculptedSkullMedallion(center mcpgVec3, radius, depth float64) {
	// Weathered limestone shield keystone backing
	b.addBox(mcpgMatLimestone, center.X, center.Y, center.Z-depth*0.35, radius*2.15, radius*2.35, depth*0.65)
	b.addCylinder(mcpgMatBronze, mcpgV(center.X, center.Y, center.Z-depth*0.05), mcpgV(center.X, center.Y, center.Z+depth*0.18), radius*1.02, radius*0.96, 14, true, true)

	// Crossed bones / gothic cross behind skull
	b.addOrientedBox(mcpgMatBronze, mcpgV(center.X, center.Y-radius*0.04, center.Z+depth*0.18), mcpgV(1, 1, 0), mcpgV(-1, 1, 0), mcpgV(0, 0, 1), radius*1.65, radius*0.18, depth*0.18)
	b.addOrientedBox(mcpgMatBronze, mcpgV(center.X, center.Y-radius*0.04, center.Z+depth*0.18), mcpgV(1, -1, 0), mcpgV(1, 1, 0), mcpgV(0, 0, 1), radius*1.65, radius*0.18, depth*0.18)

	// Sculpted bronze skull cranium, brow, cheekbones & jaw
	cz := center.Z + depth*0.34
	b.addSphere(mcpgMatBronze, mcpgV(center.X, center.Y+radius*0.16, cz), radius*0.46, radius*0.44, depth*0.38, 8, 10)
	// Brow ridge
	b.addBox(mcpgMatBronze, center.X, center.Y+radius*0.14, cz+depth*0.24, radius*0.72, radius*0.12, depth*0.18)
	// Dark basalt recessed eye sockets
	b.addSphere(mcpgMatBasalt, mcpgV(center.X-radius*0.18, center.Y+radius*0.02, cz+depth*0.25), radius*0.13, radius*0.12, depth*0.14, 5, 6)
	b.addSphere(mcpgMatBasalt, mcpgV(center.X+radius*0.18, center.Y+radius*0.02, cz+depth*0.25), radius*0.13, radius*0.12, depth*0.14, 5, 6)
	// Cheekbones & nasal bridge
	b.addBox(mcpgMatBronze, center.X-radius*0.26, center.Y-radius*0.10, cz+depth*0.18, radius*0.20, radius*0.14, depth*0.20)
	b.addBox(mcpgMatBronze, center.X+radius*0.26, center.Y-radius*0.10, cz+depth*0.18, radius*0.20, radius*0.14, depth*0.20)
	// Jaw / teeth block
	b.addBox(mcpgMatBronze, center.X, center.Y-radius*0.28, cz+depth*0.14, radius*0.44, radius*0.24, depth*0.24)
}

func (b *mcpgSceneBuilder) addWallTorchSconce(mount mcpgVec3, side float64, scale float64) {
	// Iron wall backplate
	b.addBox(mcpgMatIron, mount.X, mount.Y, mount.Z+scale*0.05, scale*0.22, scale*0.62, scale*0.08)
	b.addSphere(mcpgMatBronze, mcpgV(mount.X, mount.Y+scale*0.24, mount.Z+scale*0.10), scale*0.05, scale*0.05, scale*0.04, 5, 6)
	b.addSphere(mcpgMatBronze, mcpgV(mount.X, mount.Y-scale*0.24, mount.Z+scale*0.10), scale*0.05, scale*0.05, scale*0.04, 5, 6)

	// Angled iron arm projecting forward (+Z)
	bowlBase := mcpgV(mount.X+side*scale*0.04, mount.Y+scale*0.12, mount.Z+scale*0.44)
	b.addCylinder(mcpgMatIron, mcpgV(mount.X, mount.Y-scale*0.14, mount.Z+scale*0.08), bowlBase, scale*0.045, scale*0.04, 6, true, true)
	b.addCylinder(mcpgMatIron, mcpgV(mount.X, mount.Y+scale*0.10, mount.Z+scale*0.08), mcpgV(bowlBase.X, bowlBase.Y+scale*0.10, bowlBase.Z), scale*0.035, scale*0.03, 6, true, true)

	// Iron fire basket
	basketProf := [][2]float64{
		{scale * 0.04, 0.0},
		{scale * 0.14, scale * 0.12},
		{scale * 0.18, scale * 0.28},
		{scale * 0.15, scale * 0.30},
	}
	b.addLathe(mcpgMatIron, bowlBase, basketProf, 8)
	b.addCylinder(mcpgMatBronze, mcpgV(bowlBase.X, bowlBase.Y+scale*0.22, bowlBase.Z), mcpgV(bowlBase.X, bowlBase.Y+scale*0.27, bowlBase.Z), scale*0.185, scale*0.185, 8, false, false)

	// Emissive flame
	b.addLanternFlame(mcpgV(bowlBase.X, bowlBase.Y+scale*0.25, bowlBase.Z), scale*0.13, scale*0.52)
}

func (b *mcpgSceneBuilder) buildCemetery(opts mcpgOptions) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	pierW := math.Min(W*0.18, 0.92)
	pierD := math.Min(D*0.72, 0.96)
	pierH := H * 0.68
	openingW := W - 2*pierW
	if openingW < W*0.46 {
		pierW = W * 0.22
		openingW = W - 2*pierW
	}
	pierCX := openingW*0.5 + pierW*0.5
	thresholdH := math.Min(H*0.032, 0.14)

	// Dark basalt threshold slab spanning between piers
	b.addBox(mcpgMatBasalt, 0, thresholdH*0.5, 0, openingW+pierW*0.5, thresholdH, pierD*1.12)

	// Twin weathered carved-limestone gate piers
	for _, side := range []float64{-1, 1} {
		px := side * pierCX
		// Stepped dark basalt plinth
		b.addBox(mcpgMatBasalt, px, H*0.045, 0, pierW*1.22, H*0.09, pierD*1.22)
		b.addBox(mcpgMatLimestone, px, H*0.11, 0, pierW*1.12, H*0.05, pierD*1.12)

		// Main pier shaft
		shaftBot := H * 0.135
		shaftTop := pierH - H*0.06
		shaftH := shaftTop - shaftBot
		b.addBox(mcpgMatLimestone, px, (shaftBot+shaftTop)*0.5, 0, pierW*0.92, shaftH, pierD*0.92)

		// Rusticated corner pilasters + recessed gothic lancet panel trim on front and back
		for _, sz := range []float64{-1, 1} {
			zFace := sz * (pierD*0.46 + 0.025)
			b.addBox(mcpgMatLimestone, px-pierW*0.34, (shaftBot+shaftTop)*0.5, zFace, pierW*0.16, shaftH*0.92, 0.05)
			b.addBox(mcpgMatLimestone, px+pierW*0.34, (shaftBot+shaftTop)*0.5, zFace, pierW*0.16, shaftH*0.92, 0.05)
			b.addBox(mcpgMatBasalt, px, (shaftBot+shaftTop)*0.5, sz*(pierD*0.45), pierW*0.46, shaftH*0.76, 0.03)
		}

		// Stepped stone cornice cap
		b.addBox(mcpgMatLimestone, px, pierH-H*0.04, 0, pierW*1.10, H*0.04, pierD*1.10)
		b.addBox(mcpgMatBasalt, px, pierH-H*0.01, 0, pierW*1.20, H*0.03, pierD*1.20)

		// Stone urn & wrought-iron lantern finial atop each pier
		b.addStonePierLantern(mcpgV(px, pierH+H*0.005, 0), pierW*0.92, H*0.24)

		// Iron hinge pintles protruding into gate opening
		innerX := side * (openingW * 0.5)
		for _, hy := range []float64{thresholdH + pierH*0.18, thresholdH + pierH*0.76} {
			b.addBox(mcpgMatIron, innerX-side*0.05, hy, 0, 0.12, 0.08, 0.09)
			b.addCylinder(mcpgMatBronze, mcpgV(innerX-side*0.09, hy-0.06, 0), mcpgV(innerX-side*0.09, hy+0.08, 0), 0.025, 0.025, 6, true, true)
		}

		// Mossy accents at pier base and cornice edge
		b.addMossCluster(mcpgV(px-side*pierW*0.42, H*0.09, pierD*0.48), pierW*0.24, 3)
		b.addMossCluster(mcpgV(px+side*pierW*0.30, pierH+0.005, pierD*0.42), pierW*0.16, 2)
	}

	// Overarching scrolled wrought-iron crest arch spanning between the piers
	archBaseY := pierH - H*0.05
	archPeakY := H * 0.96
	archSpanR := openingW * 0.52
	archSegs := 18
	var prevOuter, prevInner mcpgVec3
	for i := 0; i <= archSegs; i++ {
		t := float64(i) / float64(archSegs)
		ang := math.Pi * (1.0 - t)
		x := math.Cos(ang) * archSpanR
		s := math.Sin(ang)
		yInner := archBaseY + s*(archPeakY-archBaseY-H*0.09)
		yOuter := archBaseY + s*(archPeakY-archBaseY)
		curInner := mcpgV(x, yInner, 0)
		curOuter := mcpgV(x, yOuter, 0)
		if i > 0 {
			b.addBeam(mcpgMatIron, prevInner, curInner, 0.055, 0.065)
			b.addBeam(mcpgMatIron, prevOuter, curOuter, 0.06, 0.07)
			if i%2 == 1 {
				b.addBeam(mcpgMatIron, curInner, curOuter, 0.032, 0.04)
				// Scrolled iron ring between arch ribs
				mid := mcpgMul(mcpgAdd(curInner, curOuter), 0.5)
				ringR := mcpgLen(mcpgSub(curOuter, curInner)) * 0.36
				if ringR > 0.025 {
					b.addTorusArcXY(mcpgMatIron, mid, ringR, 0.016, 0, 2*math.Pi, 10, 5)
				}
				// Crest spear spikes
				b.addSpearTip(mcpgMatIron, curOuter, 0.024, H*0.055)
			}
		}
		prevInner = curInner
		prevOuter = curOuter
	}
	// Central bronze gothic cross medallion at crest apex
	b.addTorusArcXY(mcpgMatBronze, mcpgV(0, archPeakY-H*0.04, 0), H*0.065, 0.022, 0, 2*math.Pi, 14, 6)
	b.addGothicCross(mcpgMatBronze, mcpgV(0, archPeakY+H*0.02, 0), H*0.14, 0.032)

	// Twin hinged spear-tipped wrought-iron gate leaves
	leafGap := 0.04
	leafW := openingW*0.5 - leafGap
	leafBot := thresholdH + 0.04
	leafBaseH := pierH * 0.78
	leafPeakH := pierH * 0.94
	swingMax := 85.0 * math.Pi / 180.0

	for _, side := range []float64{-1, 1} {
		hingeX := side * (openingW*0.5 - 0.04)
		// Swing inward (-Z): left leaf (side=-1) rotates +angle, right leaf (side=+1) rotates -angle
		yaw := -side * opts.Open * swingMax
		b.withLeafPivot(mcpgV(hingeX, 0, 0), yaw, func() {
			xHinge := hingeX
			xMeet := side * leafGap
			xMin, xMax := math.Min(xHinge, xMeet), math.Max(xHinge, xMeet)
			cx := (xMin + xMax) * 0.5

			// Vertical stiles (hinge stile & meeting stile)
			b.addBox(mcpgMatIron, xHinge, (leafBot+leafBaseH)*0.5, 0, 0.065, leafBaseH-leafBot, 0.065)
			b.addBox(mcpgMatIron, xMeet, (leafBot+leafPeakH)*0.5, 0, 0.06, leafPeakH-leafBot, 0.065)

			// Horizontal rails (bottom kickplate, lower rail, lock rail, upper rail)
			b.addBox(mcpgMatIron, cx, leafBot+0.09, 0, leafW, 0.18, 0.055)
			b.addBox(mcpgMatIron, cx, leafBot+leafBaseH*0.24, 0, leafW, 0.055, 0.055)
			b.addBox(mcpgMatIron, cx, leafBot+leafBaseH*0.56, 0, leafW, 0.06, 0.06)

			// Sweeping sloped top rail from hinge side up to center meeting stile
			b.addBeam(mcpgMatIron, mcpgV(xHinge, leafBaseH, 0), mcpgV(xMeet, leafPeakH, 0), 0.055, 0.06)

			// Vertical pickets with spear-tipped finials
			numPickets := 7
			for i := 1; i < numPickets; i++ {
				frac := float64(i) / float64(numPickets)
				px := xHinge + (xMeet-xHinge)*frac
				topY := leafBaseH + (leafPeakH-leafBaseH)*frac
				b.addCylinder(mcpgMatIron, mcpgV(px, leafBot+0.16, 0), mcpgV(px, topY+0.06, 0), 0.018, 0.018, 6, true, true)
				b.addSpearTip(mcpgMatIron, mcpgV(px, topY+0.06, 0), 0.025, 0.22)
				// Decorative bronze collar ring on alternate pickets
				if i%2 == 0 {
					b.addCylinder(mcpgMatBronze, mcpgV(px, leafBot+leafBaseH*0.54, 0), mcpgV(px, leafBot+leafBaseH*0.58, 0), 0.028, 0.028, 6, true, true)
				}
			}

			// Decorative iron scrollwork in the lower & middle panels
			scrollR := math.Min(leafW*0.16, 0.18)
			for _, f := range []float64{0.28, 0.50, 0.72} {
				sx := xHinge + (xMeet-xHinge)*f
				b.addTorusArcXY(mcpgMatIron, mcpgV(sx, leafBot+leafBaseH*0.14, 0), scrollR*0.72, 0.015, 0, 2*math.Pi, 10, 5)
				b.addTorusArcXY(mcpgMatIron, mcpgV(sx, leafBot+leafBaseH*0.66, 0), scrollR*0.64, 0.014, 0, 2*math.Pi, 10, 5)
			}

			// Bronze lock escutcheon and handle ring near meeting stile
			lockX := xMeet + side*0.11
			lockY := leafBot + leafBaseH*0.46
			b.addBox(mcpgMatBronze, lockX, lockY, 0, 0.11, 0.24, 0.075)
			b.addTorusArcXY(mcpgMatBronze, mcpgV(lockX, lockY-0.06, 0.055), 0.055, 0.014, 0, 2*math.Pi, 10, 5)
		})
	}
}

func (b *mcpgSceneBuilder) buildMausoleum(opts mcpgOptions) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	stepCount := 3
	stepTotalH := math.Min(H*0.09, 0.42)
	stepH := stepTotalH / float64(stepCount)

	// Stepped dark basalt threshold stairs
	for i := 0; i < stepCount; i++ {
		sy := (float64(i) + 0.5) * stepH
		sw := W * (0.86 - float64(i)*0.05)
		sd := D * (1.0 - float64(i)*0.16)
		sz := D*0.18 - float64(i)*D*0.09
		b.addBox(mcpgMatBasalt, 0, sy, sz, sw, stepH, sd)
	}

	portalW := W * 0.50
	pilasterW := (W - portalW) * 0.5
	pilasterCX := portalW*0.5 + pilasterW*0.5
	facadeD := D * 0.62
	facadeZ := -D * 0.14
	springY := stepTotalH + (H-stepTotalH)*0.52
	archApexY := H * 0.84

	// Flanking heavy weathered limestone buttress pilasters
	for _, side := range []float64{-1, 1} {
		px := side * pilasterCX
		// Dark basalt base plinth
		b.addBox(mcpgMatBasalt, px, H*0.08, facadeZ, pilasterW*1.08, H*0.16, facadeD*1.12)
		// Main weathered limestone pier mass
		b.addBox(mcpgMatLimestone, px, (H*0.16+H*0.76)*0.5, facadeZ, pilasterW*0.96, H*0.60, facadeD)
		// Outer stepped buttress rib
		b.addBox(mcpgMatLimestone, px+side*pilasterW*0.36, H*0.42, facadeZ+facadeD*0.12, pilasterW*0.30, H*0.68, facadeD*0.86)
		// Gabled stone cornice cap
		b.addBox(mcpgMatBasalt, px, H*0.78, facadeZ, pilasterW*1.08, H*0.05, facadeD*1.12)
		b.addCylinder(mcpgMatLimestone, mcpgV(px, H*0.805, facadeZ), mcpgV(px, H*0.89, facadeZ), pilasterW*0.42, 0.04, 4, true, true)

		// Flanking wrought-iron wall torch sconces mounted on pilasters
		b.addWallTorchSconce(mcpgV(px-side*pilasterW*0.08, stepTotalH+(H-stepTotalH)*0.42, facadeZ+facadeD*0.50), side, math.Min(pilasterW*0.62, 0.55))

		// Mossy tufts at step corners and cornice
		b.addMossCluster(mcpgV(px-side*pilasterW*0.32, stepTotalH, facadeZ+facadeD*0.52), pilasterW*0.20, 3)
		b.addMossCluster(mcpgV(px+side*pilasterW*0.22, H*0.805, facadeZ+facadeD*0.35), pilasterW*0.16, 2)
	}

	// Pointed gothic arch voussoirs (two stepped concentric stone orders)
	halfSpan := portalW * 0.5
	archRise := archApexY - springY
	archSegs := 10
	for order := 0; order < 2; order++ {
		mat := mcpgMatLimestone
		zOff := facadeZ + facadeD*0.12
		dOrder := facadeD * 0.88
		rPad := 0.0
		if order == 1 {
			mat = mcpgMatBasalt
			zOff = facadeZ - facadeD*0.06
			dOrder = facadeD * 0.62
			rPad = -portalW * 0.055
		}
		for _, side := range []float64{-1, 1} {
			for i := 0; i < archSegs; i++ {
				t0 := float64(i) / float64(archSegs)
				t1 := float64(i+1) / float64(archSegs)
				tm := 0.5 * (t0 + t1)
				// Pointed arch curve: x moves from side*(halfSpan+rPad) to 0, y rises smoothly with pointed tangent
				x0 := side * (halfSpan + rPad) * math.Cos(t0*math.Pi*0.5)
				y0 := springY + archRise*math.Sin(t0*math.Pi*0.5)
				x1 := side * (halfSpan + rPad) * math.Cos(t1*math.Pi*0.5)
				y1 := springY + archRise*math.Sin(t1*math.Pi*0.5)
				p0 := mcpgV(x0, y0, zOff)
				p1 := mcpgV(x1, y1, zOff)
				segDir := mcpgSub(p1, p0)
				segLen := mcpgLen(segDir)
				mid := mcpgMul(mcpgAdd(p0, p1), 0.5)
				// Outward radial normal in XY
				out := mcpgNorm(mcpgV(side*math.Sin(tm*math.Pi*0.5+0.25), math.Cos(tm*math.Pi*0.5-0.15), 0))
				vThick := portalW * (0.14 - float64(order)*0.03)
				center := mcpgAdd(mid, mcpgMul(out, vThick*0.5))
				b.addOrientedBox(mat, center, out, mcpgNorm(segDir), mcpgV(0, 0, 1), vThick, segLen*1.08, dOrder)
			}
		}
	}

	// Sloped gothic pediment gable above the arch + stone finial cross
	gablePeakY := H * 0.94
	gableBaseY := H * 0.78
	b.addBox(mcpgMatLimestone, 0, (gableBaseY+archApexY)*0.5, facadeZ-facadeD*0.04, portalW*1.12, math.Max(0.16, archApexY-gableBaseY+0.24), facadeD*0.86)
	for _, side := range []float64{-1, 1} {
		p0 := mcpgV(side*(W*0.50), gableBaseY, facadeZ+facadeD*0.02)
		p1 := mcpgV(0, gablePeakY, facadeZ+facadeD*0.02)
		b.addBeam(mcpgMatBasalt, p0, p1, H*0.048, facadeD*1.10)
	}
	b.addGothicCross(mcpgMatLimestone, mcpgV(0, gablePeakY+H*0.055, facadeZ+facadeD*0.02), H*0.12, H*0.025)

	// Sculpted skull-and-cross keystone medallion at the pointed arch apex
	b.addSculptedSkullMedallion(mcpgV(0, archApexY+H*0.02, facadeZ+facadeD*0.46), math.Min(portalW*0.14, 0.34), facadeD*0.22)

	// Heavy recessed bronze-studded double tomb doors (hinged on inner portal jambs)
	doorGap := 0.03
	doorW := portalW*0.5 - doorGap - 0.04
	doorBot := stepTotalH + 0.02
	doorTop := springY + archRise*0.72
	doorH := doorTop - doorBot
	doorZ := facadeZ - facadeD*0.18
	doorThick := math.Min(facadeD*0.18, 0.14)
	swingMax := 80.0 * math.Pi / 180.0

	for _, side := range []float64{-1, 1} {
		hingeX := side * (portalW*0.5 - 0.04)
		yaw := -side * opts.Open * swingMax
		b.withLeafPivot(mcpgV(hingeX, 0, doorZ), yaw, func() {
			xMeet := side * doorGap
			cx := 0.5 * (hingeX + xMeet)
			cy := doorBot + doorH*0.5

			// Heavy dark basalt / iron-sheathed tomb door slab
			b.addBox(mcpgMatBasalt, cx, cy, doorZ, doorW, doorH, doorThick)
			// Forged iron border stiles and crossbands
			b.addBox(mcpgMatIron, hingeX-side*0.05, cy, doorZ, 0.10, doorH, doorThick*1.18)
			b.addBox(mcpgMatIron, xMeet+side*0.04, cy, doorZ, 0.08, doorH, doorThick*1.18)
			for _, frac := range []float64{0.10, 0.48, 0.86} {
				ry := doorBot + doorH*frac
				b.addBox(mcpgMatIron, cx, ry, doorZ, doorW, 0.11, doorThick*1.24)
			}

			// Patinated bronze pyramid studs arranged across door face
			for row := 0; row < 4; row++ {
				sy := doorBot + doorH*(0.18+float64(row)*0.22)
				for col := 0; col < 3; col++ {
					sx := hingeX + (xMeet-hingeX)*(0.22+float64(col)*0.28)
					b.addCylinder(mcpgMatBronze, mcpgV(sx, sy, doorZ+doorThick*0.5), mcpgV(sx, sy, doorZ+doorThick*0.5+0.045), 0.032, 0.004, 4, true, true)
				}
			}

			// Bronze lion-ring door knocker
			kx := xMeet + side*doorW*0.26
			ky := doorBot + doorH*0.44
			b.addSphere(mcpgMatBronze, mcpgV(kx, ky, doorZ+doorThick*0.58), 0.075, 0.085, 0.055, 6, 8)
			b.addTorusArcXY(mcpgMatBronze, mcpgV(kx, ky-0.09, doorZ+doorThick*0.64), 0.085, 0.018, 0, 2*math.Pi, 12, 6)
		})
	}
}

func (b *mcpgSceneBuilder) buildIron(opts mcpgOptions) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	postW := math.Min(W*0.095, 0.42)
	postH := H * 0.70
	openingW := W - 2*postW*1.6
	if openingW < W*0.62 {
		openingW = W * 0.68
	}
	postCX := openingW*0.5 + postW*0.55
	plinthH := math.Min(H*0.11, 0.48)

	// Narrow basalt threshold curb
	b.addBox(mcpgMatBasalt, 0, 0.04, 0, openingW+postW*1.6, 0.08, math.Min(D*0.48, 0.64))

	// Twin estate corner iron posts on compact basalt plinths with glowing amber lamps
	for _, side := range []float64{-1, 1} {
		px := side * postCX
		// Stepped dark basalt plinth
		b.addBox(mcpgMatBasalt, px, plinthH*0.45, 0, postW*1.65, plinthH*0.90, postW*1.65)
		b.addBox(mcpgMatLimestone, px, plinthH*0.96, 0, postW*1.45, plinthH*0.18, postW*1.45)

		// Fluted wrought-iron estate post (4 clustered corner rods + central core + bronze collars)
		shaftBot := plinthH * 1.05
		shaftTop := postH
		b.addBox(mcpgMatIron, px, (shaftBot+shaftTop)*0.5, 0, postW*0.68, shaftTop-shaftBot, postW*0.68)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				rx := px + sx*postW*0.36
				rz := sz * postW * 0.36
				b.addCylinder(mcpgMatIron, mcpgV(rx, shaftBot, rz), mcpgV(rx, shaftTop, rz), postW*0.10, postW*0.10, 6, true, true)
			}
		}
		for _, frac := range []float64{0.08, 0.50, 0.94} {
			cy := shaftBot + (shaftTop-shaftBot)*frac
			b.addBox(mcpgMatBronze, px, cy, 0, postW*0.96, 0.07, postW*0.96)
		}

		// Ornate outer scroll buttress on each post
		b.addTorusArcXY(mcpgMatIron, mcpgV(px+side*postW*0.72, shaftBot+0.35, 0), postW*0.58, 0.025, 0, 2*math.Pi, 12, 5)
		b.addTorusArcXY(mcpgMatIron, mcpgV(px+side*postW*0.60, shaftBot+1.15, 0), postW*0.42, 0.022, 0, 2*math.Pi, 12, 5)

		// Glowing amber baroque estate gate lamp atop each post
		lampBot := shaftTop + 0.02
		lampH := H * 0.24
		b.addCylinder(mcpgMatBronze, mcpgV(px, lampBot, 0), mcpgV(px, lampBot+lampH*0.14, 0), postW*0.42, postW*0.26, 8, true, true)
		cageBot := lampBot + lampH*0.14
		cageTop := lampBot + lampH*0.68
		cageR := postW * 0.58
		b.addCylinder(mcpgMatIron, mcpgV(px, cageBot, 0), mcpgV(px, cageBot+0.04, 0), cageR*0.85, cageR*0.92, 6, true, true)
		b.addCylinder(mcpgMatIron, mcpgV(px, cageTop-0.04, 0), mcpgV(px, cageTop, 0), cageR*1.08, cageR*1.12, 6, true, true)
		for k := 0; k < 6; k++ {
			ang := float64(k) * math.Pi / 3.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.addCylinder(mcpgMatIron, mcpgV(px+ca*cageR*0.82, cageBot, sa*cageR*0.82), mcpgV(px+ca*cageR*1.02, cageTop, sa*cageR*1.02), 0.016, 0.016, 5, true, true)
		}
		// Emissive amber globe/flame inside lamp
		b.addLanternFlame(mcpgV(px, cageBot+0.05, 0), cageR*0.46, (cageTop-cageBot)*0.78)
		// Peaked iron spire cap
		b.addCylinder(mcpgMatIron, mcpgV(px, cageTop, 0), mcpgV(px, lampBot+lampH*0.88, 0), cageR*1.18, 0.025, 6, true, true)
		b.addSpearTip(mcpgMatBronze, mcpgV(px, lampBot+lampH*0.87, 0), 0.026, lampH*0.14)

		// Moss at plinth corners
		b.addMossCluster(mcpgV(px-side*postW*0.55, 0.05, postW*0.72), postW*0.32, 2)
	}

	// Overarching baroque scrollwork overthrow with gothic quatrefoil tracery
	overBot := postH - H*0.03
	overPeak := H * 0.96
	halfSpan := openingW * 0.52
	archSegs := 20
	var prevLo, prevHi mcpgVec3
	for i := 0; i <= archSegs; i++ {
		t := float64(i) / float64(archSegs)
		x := -halfSpan + 2*halfSpan*t
		s := math.Sin(t * math.Pi)
		// Baroque ogee-influenced rise
		rise := math.Pow(s, 0.78)
		lo := mcpgV(x, overBot+rise*(overPeak-overBot-H*0.10), 0)
		hi := mcpgV(x, overBot+rise*(overPeak-overBot), 0)
		if i > 0 {
			b.addBeam(mcpgMatIron, prevLo, lo, 0.045, 0.055)
			b.addBeam(mcpgMatIron, prevHi, hi, 0.05, 0.06)
			if i%2 == 0 {
				b.addSpearTip(mcpgMatIron, hi, 0.02, H*0.05)
			}
		}
		prevLo, prevHi = lo, hi
	}
	// Central & flanking quatrefoil tracery rings in the overthrow
	b.addQuatrefoil(mcpgMatBronze, mcpgV(0, overPeak-H*0.08, 0), H*0.085, 0.018)
	b.addQuatrefoil(mcpgMatIron, mcpgV(-openingW*0.26, overBot+(overPeak-overBot)*0.55, 0), H*0.055, 0.015)
	b.addQuatrefoil(mcpgMatIron, mcpgV(openingW*0.26, overBot+(overPeak-overBot)*0.55, 0), H*0.055, 0.015)
	b.addSpearTip(mcpgMatBronze, mcpgV(0, overPeak, 0), 0.03, H*0.09)

	// Twin ornate baroque wrought-iron double grille gate leaves
	leafGap := 0.035
	leafW := openingW*0.5 - leafGap
	leafBot := 0.11
	leafBaseH := postH * 0.80
	leafPeakH := postH * 0.97
	swingMax := 85.0 * math.Pi / 180.0

	for _, side := range []float64{-1, 1} {
		hingeX := side * (openingW*0.5 - 0.03)
		yaw := -side * opts.Open * swingMax
		b.withLeafPivot(mcpgV(hingeX, 0, 0), yaw, func() {
			xMeet := side * leafGap
			cx := 0.5 * (hingeX + xMeet)

			// Heavy baroque outer stiles & horizontal rails
			b.addBox(mcpgMatIron, hingeX, (leafBot+leafBaseH)*0.5, 0, 0.06, leafBaseH-leafBot, 0.06)
			b.addBox(mcpgMatIron, xMeet, (leafBot+leafPeakH)*0.5, 0, 0.055, leafPeakH-leafBot, 0.06)
			b.addBox(mcpgMatIron, cx, leafBot+0.06, 0, leafW, 0.10, 0.055)
			b.addBox(mcpgMatIron, cx, leafBot+leafBaseH*0.26, 0, leafW, 0.05, 0.055)
			b.addBox(mcpgMatIron, cx, leafBot+leafBaseH*0.56, 0, leafW, 0.055, 0.055)
			b.addBeam(mcpgMatIron, mcpgV(hingeX, leafBaseH, 0), mcpgV(xMeet, leafPeakH, 0), 0.055, 0.055)

			// Twisted/beaded balusters & spear-tipped pickets
			numBars := 8
			for i := 1; i < numBars; i++ {
				frac := float64(i) / float64(numBars)
				bx := hingeX + (xMeet-hingeX)*frac
				topY := leafBaseH + (leafPeakH-leafBaseH)*frac
				b.addCylinder(mcpgMatIron, mcpgV(bx, leafBot+0.09, 0), mcpgV(bx, topY+0.06, 0), 0.017, 0.017, 6, true, true)
				b.addSpearTip(mcpgMatIron, mcpgV(bx, topY+0.06, 0), 0.024, 0.24)
				// Beaded twist collars along alternating balusters
				if i%2 == 1 {
					for k := 0; k < 4; k++ {
						by := leafBot + leafBaseH*(0.32+float64(k)*0.14)
						b.addSphere(mcpgMatIron, mcpgV(bx, by, 0), 0.032, 0.024, 0.032, 5, 6)
					}
				}
			}

			// Central gothic quatrefoil tracery medallion on each leaf
			qR := math.Min(leafW*0.22, 0.30)
			b.addQuatrefoil(mcpgMatBronze, mcpgV(cx, leafBot+leafBaseH*0.41, 0), qR, 0.016)

			// Lower C-scrolls
			for _, f := range []float64{0.25, 0.50, 0.75} {
				sx := hingeX + (xMeet-hingeX)*f
				b.addTorusArcXY(mcpgMatIron, mcpgV(sx, leafBot+leafBaseH*0.15, 0), math.Min(leafW*0.11, 0.14), 0.014, 0, 2*math.Pi, 10, 5)
			}

			// Chained lock bar stub & bronze padlock on meeting stile
			lockY := leafBot + leafBaseH*0.44
			b.addBox(mcpgMatIron, xMeet+side*0.14, lockY, 0.055, 0.28, 0.045, 0.035)
			if side > 0 {
				// Heavy patinated bronze padlock hanging from right lock bar
				b.addBox(mcpgMatBronze, xMeet+0.07, lockY-0.11, 0.068, 0.10, 0.13, 0.05)
				b.addTorusArcXY(mcpgMatIron, mcpgV(xMeet+0.07, lockY-0.02, 0.068), 0.036, 0.011, 0, math.Pi, 8, 5)
			}
			// Draped iron chain links hanging from lock bar
			chainLinks := 5
			for k := 0; k < chainLinks; k++ {
				t := float64(k) / float64(chainLinks)
				lx := xMeet + side*(0.06+t*0.22)
				ly := lockY - 0.05 - math.Sin(t*math.Pi)*0.18 - opts.Open*0.06*t
				b.addTorusArcXY(mcpgMatIron, mcpgV(lx, ly, 0.072), 0.026, 0.008, 0, 2*math.Pi, 8, 4)
			}
		})
	}
}

func mcpgBuild(opts mcpgOptions) (*scenemodel.Built, mcpgReport, error) {
	b := mcpgNewBuilder(opts.Seed)

	switch opts.Style {
	case "cemetery":
		b.buildCemetery(opts)
	case "mausoleum":
		b.buildMausoleum(opts)
	case "iron":
		b.buildIron(opts)
	default:
		return nil, mcpgReport{}, fmt.Errorf("gen mesh cryptgate: unknown style %q", opts.Style)
	}

	// Ground mesh cleanly at y = 0 and compute bounds.
	minY := math.Inf(1)
	for i := range b.sub {
		for _, p := range b.sub[i].positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mcpgReport{}, fmt.Errorf("gen mesh cryptgate: generated empty geometry")
	}
	shiftY := float32(-minY)
	if math.Abs(minY) > 1e-7 {
		for i := range b.sub {
			for j := range b.sub[i].positions {
				b.sub[i].positions[j].Y += shiftY
			}
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	matSpecs := mcpgMaterials()

	var parts []scenemodel.Part
	var matNames []string
	totalVerts := 0
	totalTris := 0
	hasEmissive := false

	for id := mcpgMatID(0); id < mcpgMatCount; id++ {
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
			Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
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
		bMin[axis] = mcpgCleanZero(bMin[axis])
		bMax[axis] = mcpgCleanZero(bMax[axis])
	}

	nodeName := "cryptgate_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mcpgReport{}, err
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

	rep := mcpgReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Open:        opts.Open,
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

func mcpgWriteGLB(outPath string, opts mcpgOptions) (mcpgReport, error) {
	built, rep, err := mcpgBuild(opts)
	if err != nil {
		return mcpgReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcpgReport{}, fmt.Errorf("gen mesh cryptgate: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcpgReport{}, err
	}
	if err := mcpgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcpgReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mcpgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcryptgate-*.tmp")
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

func mcpgCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}
