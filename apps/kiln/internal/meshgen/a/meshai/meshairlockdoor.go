package meshai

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

const (
	malkdStyleStarship  = "starship"
	malkdStyleSubmarine = "submarine"
	malkdStyleBunker    = "bunker"

	malkdMatSteel     = "steel"
	malkdMatTitanium  = "titanium"
	malkdMatNaval     = "naval"
	malkdMatWeathered = "weathered"
	malkdMatCeramic   = "ceramic"

	malkdDefaultStyle    = malkdStyleStarship
	malkdDefaultMaterial = malkdMatSteel
	malkdDefaultWidth    = 2.6
	malkdDefaultDepth    = 0.7
	malkdDefaultHeight   = 2.8
	malkdDefaultOpen     = 0.0
	malkdDefaultLit      = true
	malkdDefaultSeed     = int64(1)

	malkdEps = 1e-12
)

var MeshairlockdoorCommand = &clikit.Command{
	Name:    "meshairlockdoor",
	Summary: "Generate procedural pressurized starship airlock, submarine wheel-dogged bulkhead, and bunker blast vault door GLBs",
	Define:  malkdDefine,
}

type malkdOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Open     float64
	Lit      bool
	Seed     int64
}

type malkdReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        float64    `json:"open"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type malkdResult struct {
	clikit.Result
	malkdReport
}

func malkdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		openFrac float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", malkdDefaultStyle, "airlock door `style`: starship, submarine, or bunker")
	fs.StringVar(&material, "material", malkdDefaultMaterial, "surface `material` preset: steel, titanium, naval, weathered, or ceramic")
	fs.Float64Var(&width, "width", malkdDefaultWidth, "overall assembly `width` along X in meters (> 0)")
	fs.Float64Var(&depth, "depth", malkdDefaultDepth, "overall bulkhead frame `depth` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", malkdDefaultHeight, "overall assembly `height` along Y in meters (> 0)")
	fs.Float64Var(&openFrac, "open", malkdDefaultOpen, "door leaf opening `fraction` (0.0..1.0)")
	fs.BoolVar(&lit, "lit", malkdDefaultLit, "include glowing status indicator, keypad display, and hazard beacon")
	fs.Int64Var(&seed, "seed", malkdDefaultSeed, "deterministic PRNG `seed` for bolt, conduit, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh airlockdoor takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh airlockdoor needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !malkdValidStyle(style) {
			return clikit.Usagef("-style must be starship, submarine, or bunker, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if !malkdValidMaterial(material) {
			return clikit.Usagef("-material must be steel, titanium, naval, weathered, or ceramic, got %q", material)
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
		if math.IsNaN(openFrac) || math.IsInf(openFrac, 0) || openFrac < 0 || openFrac > 1 {
			return clikit.Usagef("-open must be in [0.0, 1.0], got %v", openFrac)
		}

		opts := malkdOptions{
			Style:    style,
			Material: material,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Open:     openFrac,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := malkdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := malkdResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshairlockdoor"},
			malkdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, open=%.2f, lit=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func malkdValidStyle(s string) bool {
	switch s {
	case malkdStyleStarship, malkdStyleSubmarine, malkdStyleBunker:
		return true
	default:
		return false
	}
}

func malkdValidMaterial(m string) bool {
	switch m {
	case malkdMatSteel, malkdMatTitanium, malkdMatNaval, malkdMatWeathered, malkdMatCeramic:
		return true
	default:
		return false
	}
}

// --- Math and Geometry Buffer ---

type malkdVec3 struct {
	x, y, z float64
}

func (v malkdVec3) add(o malkdVec3) malkdVec3 { return malkdVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v malkdVec3) sub(o malkdVec3) malkdVec3 { return malkdVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v malkdVec3) mul(s float64) malkdVec3   { return malkdVec3{v.x * s, v.y * s, v.z * s} }
func (v malkdVec3) dot(o malkdVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v malkdVec3) cross(o malkdVec3) malkdVec3 {
	return malkdVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v malkdVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v malkdVec3) norm() malkdVec3 {
	l := v.len()
	if l < malkdEps {
		return malkdVec3{0, 1, 0}
	}
	return v.mul(1.0 / l)
}
func (v malkdVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

// malkdPivot holds an optional right-handed Y-axis rotation around (px, 0, pz)
// so hinged door leaves swing cleanly toward +Z without flipping winding.
type malkdPivot struct {
	active bool
	px, pz float64
	cosA   float64
	sinA   float64
}

func (pv malkdPivot) xformPoint(p malkdVec3) malkdVec3 {
	if !pv.active {
		return p
	}
	dx := p.x - pv.px
	dz := p.z - pv.pz
	return malkdVec3{
		x: pv.px + dx*pv.cosA - dz*pv.sinA,
		y: p.y,
		z: pv.pz + dx*pv.sinA + dz*pv.cosA,
	}
}

func (pv malkdPivot) xformNormal(n malkdVec3) malkdVec3 {
	if !pv.active {
		return n
	}
	return malkdVec3{
		x: n.x*pv.cosA - n.z*pv.sinA,
		y: n.y,
		z: n.x*pv.sinA + n.z*pv.cosA,
	}
}

type malkdMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
	pivot     *malkdPivot
}

func (b *malkdMeshBuf) addVert(p, n malkdVec3, u, v float64) uint32 {
	if b.pivot != nil && b.pivot.active {
		p = b.pivot.xformPoint(p)
		n = b.pivot.xformNormal(n)
	}
	idx := uint32(len(b.positions))
	nn := n.norm()
	b.positions = append(b.positions, p.to32())
	b.normals = append(b.normals, nn.to32())
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *malkdMeshBuf) addTri(i0, i1, i2 uint32) {
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *malkdMeshBuf) addQuad(p0, p1, p2, p3, n malkdVec3) {
	nn := n.norm()
	v0 := b.addVert(p0, nn, 0, 0)
	v1 := b.addVert(p1, nn, 1, 0)
	v2 := b.addVert(p2, nn, 1, 1)
	v3 := b.addVert(p3, nn, 0, 1)
	b.addTri(v0, v1, v2)
	b.addTri(v0, v2, v3)
}

func (b *malkdMeshBuf) addQuadAuto(p0, p1, p2, p3 malkdVec3) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	b.addQuad(p0, p1, p2, p3, n)
}

func (b *malkdMeshBuf) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= malkdEps || sy <= malkdEps || sz <= malkdEps {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	b.addQuad(malkdVec3{x0, y0, z1}, malkdVec3{x1, y0, z1}, malkdVec3{x1, y1, z1}, malkdVec3{x0, y1, z1}, malkdVec3{0, 0, 1})
	// -Z back
	b.addQuad(malkdVec3{x1, y0, z0}, malkdVec3{x0, y0, z0}, malkdVec3{x0, y1, z0}, malkdVec3{x1, y1, z0}, malkdVec3{0, 0, -1})
	// +X right
	b.addQuad(malkdVec3{x1, y0, z1}, malkdVec3{x1, y0, z0}, malkdVec3{x1, y1, z0}, malkdVec3{x1, y1, z1}, malkdVec3{1, 0, 0})
	// -X left
	b.addQuad(malkdVec3{x0, y0, z0}, malkdVec3{x0, y0, z1}, malkdVec3{x0, y1, z1}, malkdVec3{x0, y1, z0}, malkdVec3{-1, 0, 0})
	// +Y top
	b.addQuad(malkdVec3{x0, y1, z1}, malkdVec3{x1, y1, z1}, malkdVec3{x1, y1, z0}, malkdVec3{x0, y1, z0}, malkdVec3{0, 1, 0})
	// -Y bottom
	b.addQuad(malkdVec3{x0, y0, z0}, malkdVec3{x1, y0, z0}, malkdVec3{x1, y0, z1}, malkdVec3{x0, y0, z1}, malkdVec3{0, -1, 0})
}

// addBeveledBox builds a box whose front (+Z) and back (-Z) faces are inset by bevel along X and Y.
func (b *malkdMeshBuf) addBeveledBox(cx, cy, cz, sx, sy, sz, bevel float64) {
	if sx <= malkdEps || sy <= malkdEps || sz <= malkdEps {
		return
	}
	maxBev := math.Min(math.Min(sx, sy), sz) * 0.25
	if bevel > maxBev {
		bevel = maxBev
	}
	if bevel <= malkdEps {
		b.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ihx, ihy, ihz := hx-bevel, hy-bevel, hz-bevel

	// 4 rings along Z: back-cap (-hz), back-shoulder (-ihz), front-shoulder (+ihz), front-cap (+hz)
	rings := [4][4]malkdVec3{
		{
			{cx - ihx, cy - ihy, cz - hz},
			{cx + ihx, cy - ihy, cz - hz},
			{cx + ihx, cy + ihy, cz - hz},
			{cx - ihx, cy + ihy, cz - hz},
		},
		{
			{cx - hx, cy - hy, cz - ihz},
			{cx + hx, cy - hy, cz - ihz},
			{cx + hx, cy + hy, cz - ihz},
			{cx - hx, cy + hy, cz - ihz},
		},
		{
			{cx - hx, cy - hy, cz + ihz},
			{cx + hx, cy - hy, cz + ihz},
			{cx + hx, cy + hy, cz + ihz},
			{cx - hx, cy + hy, cz + ihz},
		},
		{
			{cx - ihx, cy - ihy, cz + hz},
			{cx + ihx, cy - ihy, cz + hz},
			{cx + ihx, cy + ihy, cz + hz},
			{cx - ihx, cy + ihy, cz + hz},
		},
	}

	// Back cap (-Z)
	b.addQuad(rings[0][1], rings[0][0], rings[0][3], rings[0][2], malkdVec3{0, 0, -1})
	// Front cap (+Z)
	b.addQuad(rings[3][0], rings[3][1], rings[3][2], rings[3][3], malkdVec3{0, 0, 1})

	// Side strips connecting consecutive rings
	for r := 0; r < 3; r++ {
		for e := 0; e < 4; e++ {
			en := (e + 1) % 4
			b.addQuadAuto(rings[r][e], rings[r][en], rings[r+1][en], rings[r+1][e])
		}
	}
}

// addCylinderBetween builds a capped cylinder connecting p0 to p1 with radius r.
func (b *malkdMeshBuf) addCylinderBetween(p0, p1 malkdVec3, r float64, segs int) {
	if segs < 3 || r <= malkdEps {
		return
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length <= malkdEps {
		return
	}
	dir := axis.mul(1.0 / length)
	ref := malkdVec3{0, 1, 0}
	if math.Abs(dir.dot(ref)) > 0.95 {
		ref = malkdVec3{1, 0, 0}
	}
	uAxis := dir.cross(ref).norm()
	vAxis := dir.cross(uAxis).norm()

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := uAxis.mul(ca).add(vAxis.mul(sa))
		ring0[i] = b.addVert(p0.add(radial.mul(r)), radial, u, 0)
		ring1[i] = b.addVert(p1.add(radial.mul(r)), radial, u, 1)
	}
	for i := 0; i < segs; i++ {
		b.addTri(ring0[i], ring0[i+1], ring1[i+1])
		b.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	// Bottom cap (-dir)
	c0 := b.addVert(p0, dir.mul(-1), 0.5, 0.5)
	cap0 := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		radial := uAxis.mul(math.Cos(ang)).add(vAxis.mul(math.Sin(ang)))
		cap0[i] = b.addVert(p0.add(radial.mul(r)), dir.mul(-1), 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
	}
	for i := 0; i < segs; i++ {
		b.addTri(c0, cap0[(i+1)%segs], cap0[i])
	}

	// Top cap (+dir)
	c1 := b.addVert(p1, dir, 0.5, 0.5)
	cap1 := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		radial := uAxis.mul(math.Cos(ang)).add(vAxis.mul(math.Sin(ang)))
		cap1[i] = b.addVert(p1.add(radial.mul(r)), dir, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
	}
	for i := 0; i < segs; i++ {
		b.addTri(c1, cap1[i], cap1[(i+1)%segs])
	}
}

// addTorusZ builds a torus centered at (cx, cy, cz) whose hole axis is along Z.
func (b *malkdMeshBuf) addTorusZ(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 4 || majorR <= malkdEps || minorR <= malkdEps {
		return
	}
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rr := majorR + minorR*cp
			px := cx + rr*ct
			py := cy + rr*st
			pz := cz + minorR*sp
			n := malkdVec3{cp * ct, cp * st, sp}.norm()
			grid[i][j] = b.addVert(malkdVec3{px, py, pz}, n, u, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			b.addTri(grid[i][j], grid[i+1][j], grid[i+1][j+1])
			b.addTri(grid[i][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// addHollowRingZ builds a rectangular-cross-section circular ring (bezel/gasket) centered at (cx, cy, cz) with axis along Z.
func (b *malkdMeshBuf) addHollowRingZ(cx, cy, cz, innerR, outerR, thickness float64, segs int) {
	if segs < 6 || outerR <= innerR+malkdEps || thickness <= malkdEps {
		return
	}
	z0, z1 := cz-thickness*0.5, cz+thickness*0.5
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * 2.0 * math.Pi
		a1 := float64(i+1) / float64(segs) * 2.0 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0F := malkdVec3{cx + innerR*c0, cy + innerR*s0, z1}
		in1F := malkdVec3{cx + innerR*c1, cy + innerR*s1, z1}
		out0F := malkdVec3{cx + outerR*c0, cy + outerR*s0, z1}
		out1F := malkdVec3{cx + outerR*c1, cy + outerR*s1, z1}

		in0B := malkdVec3{cx + innerR*c0, cy + innerR*s0, z0}
		in1B := malkdVec3{cx + innerR*c1, cy + innerR*s1, z0}
		out0B := malkdVec3{cx + outerR*c0, cy + outerR*s0, z0}
		out1B := malkdVec3{cx + outerR*c1, cy + outerR*s1, z0}

		// Front face (+Z)
		b.addQuad(in0F, out0F, out1F, in1F, malkdVec3{0, 0, 1})
		// Back face (-Z)
		b.addQuad(out0B, in0B, in1B, out1B, malkdVec3{0, 0, -1})
		// Outer rim
		nOut := malkdVec3{c0 + c1, s0 + s1, 0}.norm()
		b.addQuad(out0B, out1B, out1F, out0F, nOut)
		// Inner bore
		nIn := malkdVec3{-(c0 + c1), -(s0 + s1), 0}.norm()
		b.addQuad(in1B, in0B, in0F, in1F, nIn)
	}
}

// addHexBoltZ adds a hexagonal bolt head protruding along +Z or -Z from zBase.
func (b *malkdMeshBuf) addHexBoltZ(cx, cy, zBase, radius, length, rotOffset float64) {
	if radius <= malkdEps || math.Abs(length) <= malkdEps {
		return
	}
	z0, z1 := zBase, zBase+length
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	const sides = 6
	var pts0 [sides]malkdVec3
	var pts1 [sides]malkdVec3
	for i := 0; i < sides; i++ {
		ang := rotOffset + float64(i)/float64(sides)*2.0*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts0[i] = malkdVec3{cx + radius*ca, cy + radius*sa, z0}
		pts1[i] = malkdVec3{cx + radius*ca, cy + radius*sa, z1}
	}
	for i := 0; i < sides; i++ {
		in := (i + 1) % sides
		b.addQuadAuto(pts0[i], pts0[in], pts1[in], pts1[i])
	}
	cF := b.addVert(malkdVec3{cx, cy, z1}, malkdVec3{0, 0, 1}, 0.5, 0.5)
	cB := b.addVert(malkdVec3{cx, cy, z0}, malkdVec3{0, 0, -1}, 0.5, 0.5)
	var fv, bv [sides]uint32
	for i := 0; i < sides; i++ {
		fv[i] = b.addVert(pts1[i], malkdVec3{0, 0, 1}, 0.5, 0.5)
		bv[i] = b.addVert(pts0[i], malkdVec3{0, 0, -1}, 0.5, 0.5)
	}
	for i := 0; i < sides; i++ {
		in := (i + 1) % sides
		b.addTri(cF, fv[i], fv[in])
		b.addTri(cB, bv[in], bv[i])
	}
}

// addDomeY builds a hemisphere dome centered at (cx, yBase, cz) rising toward +Y.
func (b *malkdMeshBuf) addDomeY(cx, yBase, cz, radius, height float64, rings, segs int) {
	if rings < 2 || segs < 6 || radius <= malkdEps || height <= malkdEps {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * 0.5 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + radius*cp*ct
			py := yBase + height*sp
			pz := cz + radius*cp*st
			n := malkdVec3{cp * ct / radius, sp / height, cp * st / radius}.norm()
			grid[r][s] = b.addVert(malkdVec3{px, py, pz}, n, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			b.addTri(grid[r][s], grid[r+1][s], grid[r+1][s+1])
			b.addTri(grid[r][s], grid[r+1][s+1], grid[r][s+1])
		}
	}
}

// addPolyExtrudeZ extrudes a 2D CCW polygon in XY from z0 to z1 with front, back, and side walls.
func (b *malkdMeshBuf) addPolyExtrudeZ(pts [][2]float64, z0, z1 float64) {
	n := len(pts)
	if n < 3 || z1 <= z0+malkdEps {
		return
	}
	cx, cy := 0.0, 0.0
	for _, p := range pts {
		cx += p[0]
		cy += p[1]
	}
	cx /= float64(n)
	cy /= float64(n)

	cF := b.addVert(malkdVec3{cx, cy, z1}, malkdVec3{0, 0, 1}, 0.5, 0.5)
	cB := b.addVert(malkdVec3{cx, cy, z0}, malkdVec3{0, 0, -1}, 0.5, 0.5)
	fv := make([]uint32, n)
	bv := make([]uint32, n)
	for i, p := range pts {
		fv[i] = b.addVert(malkdVec3{p[0], p[1], z1}, malkdVec3{0, 0, 1}, 0.5, 0.5)
		bv[i] = b.addVert(malkdVec3{p[0], p[1], z0}, malkdVec3{0, 0, -1}, 0.5, 0.5)
	}
	for i := 0; i < n; i++ {
		in := (i + 1) % n
		b.addTri(cF, fv[i], fv[in])
		b.addTri(cB, bv[in], bv[i])
		p0B := malkdVec3{pts[i][0], pts[i][1], z0}
		p1B := malkdVec3{pts[in][0], pts[in][1], z0}
		p1F := malkdVec3{pts[in][0], pts[in][1], z1}
		p0F := malkdVec3{pts[i][0], pts[i][1], z1}
		b.addQuadAuto(p0B, p1B, p1F, p0F)
	}
}

func (b *malkdMeshBuf) mesh() render3d.Mesh {
	return render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   b.indices,
	}
}

// --- Buffer Set and Palettes ---

type malkdBufSet struct {
	pivot        malkdPivot
	frameHull    malkdMeshBuf
	doorArmor    malkdMeshBuf
	accentTrim   malkdMeshBuf
	darkGasket   malkdMeshBuf
	chrome       malkdMeshBuf
	brass        malkdMeshBuf
	hazardYellow malkdMeshBuf
	glass        malkdMeshBuf
	indicatorLit malkdMeshBuf
	beaconLit    malkdMeshBuf
}

func malkdNewBufSet() *malkdBufSet {
	bs := &malkdBufSet{}
	bs.frameHull.pivot = &bs.pivot
	bs.doorArmor.pivot = &bs.pivot
	bs.accentTrim.pivot = &bs.pivot
	bs.darkGasket.pivot = &bs.pivot
	bs.chrome.pivot = &bs.pivot
	bs.brass.pivot = &bs.pivot
	bs.hazardYellow.pivot = &bs.pivot
	bs.glass.pivot = &bs.pivot
	bs.indicatorLit.pivot = &bs.pivot
	bs.beaconLit.pivot = &bs.pivot
	return bs
}

func (bs *malkdBufSet) setPivotY(px, pz, angle float64) {
	bs.pivot = malkdPivot{
		active: math.Abs(angle) > malkdEps,
		px:     px,
		pz:     pz,
		cosA:   math.Cos(angle),
		sinA:   math.Sin(angle),
	}
}

func (bs *malkdBufSet) clearPivot() {
	bs.pivot.active = false
}

type malkdPalette struct {
	frameRGB    [3]float64
	frameMetal  float32
	frameRough  float32
	doorRGB     [3]float64
	doorMetal   float32
	doorRough   float32
	trimRGB     [3]float64
	trimMetal   float32
	trimRough   float32
	brassRGB    [3]float64
	brassRough  float32
	glassRGB    [3]float64
	glassAlpha  float64
	indRGB      [3]float64
	indEmissive [3]float32
	bcnRGB      [3]float64
	bcnEmissive [3]float32
}

func malkdSelectPalette(style, mat string, openFrac float64) malkdPalette {
	var pal malkdPalette

	// Base surface material preset
	switch mat {
	case malkdMatTitanium:
		pal.frameRGB = [3]float64{0.58, 0.62, 0.68}
		pal.frameMetal = 0.85
		pal.frameRough = 0.28
		pal.doorRGB = [3]float64{0.72, 0.76, 0.81}
		pal.doorMetal = 0.82
		pal.doorRough = 0.24
		pal.trimRGB = [3]float64{0.30, 0.34, 0.40}
		pal.trimMetal = 0.78
		pal.trimRough = 0.34
	case malkdMatNaval:
		pal.frameRGB = [3]float64{0.27, 0.34, 0.38}
		pal.frameMetal = 0.62
		pal.frameRough = 0.46
		pal.doorRGB = [3]float64{0.34, 0.42, 0.45}
		pal.doorMetal = 0.58
		pal.doorRough = 0.42
		pal.trimRGB = [3]float64{0.18, 0.23, 0.26}
		pal.trimMetal = 0.70
		pal.trimRough = 0.48
	case malkdMatWeathered:
		pal.frameRGB = [3]float64{0.36, 0.31, 0.27}
		pal.frameMetal = 0.48
		pal.frameRough = 0.68
		pal.doorRGB = [3]float64{0.44, 0.36, 0.30}
		pal.doorMetal = 0.44
		pal.doorRough = 0.72
		pal.trimRGB = [3]float64{0.25, 0.20, 0.17}
		pal.trimMetal = 0.55
		pal.trimRough = 0.66
	case malkdMatCeramic:
		pal.frameRGB = [3]float64{0.78, 0.80, 0.82}
		pal.frameMetal = 0.18
		pal.frameRough = 0.32
		pal.doorRGB = [3]float64{0.88, 0.90, 0.92}
		pal.doorMetal = 0.12
		pal.doorRough = 0.26
		pal.trimRGB = [3]float64{0.34, 0.38, 0.44}
		pal.trimMetal = 0.65
		pal.trimRough = 0.38
	default: // steel
		pal.frameRGB = [3]float64{0.38, 0.41, 0.45}
		pal.frameMetal = 0.78
		pal.frameRough = 0.38
		pal.doorRGB = [3]float64{0.50, 0.53, 0.57}
		pal.doorMetal = 0.80
		pal.doorRough = 0.34
		pal.trimRGB = [3]float64{0.22, 0.24, 0.28}
		pal.trimMetal = 0.82
		pal.trimRough = 0.40
	}

	// Style-specific tint modulation, brass/alloy tone, glass tint, and indicator colors
	switch style {
	case malkdStyleSubmarine:
		pal.frameRGB = malkdBlendRGB(pal.frameRGB, [3]float64{0.22, 0.33, 0.36}, 0.30)
		pal.doorRGB = malkdBlendRGB(pal.doorRGB, [3]float64{0.28, 0.40, 0.42}, 0.25)
		pal.brassRGB = [3]float64{0.82, 0.64, 0.26}
		pal.brassRough = 0.26
		pal.glassRGB = [3]float64{0.22, 0.48, 0.54}
		pal.glassAlpha = 0.46
		if openFrac > 0.05 {
			pal.indRGB = [3]float64{0.20, 0.95, 0.45}
			pal.indEmissive = [3]float32{0.25, 1.45, 0.55}
		} else {
			pal.indRGB = [3]float64{0.98, 0.76, 0.20}
			pal.indEmissive = [3]float32{1.45, 0.95, 0.18}
		}
		pal.bcnRGB = [3]float64{1.0, 0.62, 0.14}
		pal.bcnEmissive = [3]float32{1.80, 0.90, 0.15}

	case malkdStyleBunker:
		pal.frameRGB = malkdBlendRGB(pal.frameRGB, [3]float64{0.34, 0.36, 0.32}, 0.32)
		pal.doorRGB = malkdBlendRGB(pal.doorRGB, [3]float64{0.30, 0.34, 0.28}, 0.28)
		pal.brassRGB = [3]float64{0.66, 0.52, 0.28}
		pal.brassRough = 0.38
		pal.glassRGB = [3]float64{0.32, 0.44, 0.38}
		pal.glassAlpha = 0.52
		if openFrac > 0.05 {
			pal.indRGB = [3]float64{0.28, 0.92, 0.35}
			pal.indEmissive = [3]float32{0.30, 1.40, 0.35}
		} else {
			pal.indRGB = [3]float64{0.95, 0.22, 0.18}
			pal.indEmissive = [3]float32{1.65, 0.25, 0.18}
		}
		pal.bcnRGB = [3]float64{1.0, 0.42, 0.10}
		pal.bcnEmissive = [3]float32{1.90, 0.58, 0.10}

	default: // starship
		pal.frameRGB = malkdBlendRGB(pal.frameRGB, [3]float64{0.46, 0.52, 0.60}, 0.18)
		pal.doorRGB = malkdBlendRGB(pal.doorRGB, [3]float64{0.62, 0.68, 0.76}, 0.18)
		pal.brassRGB = [3]float64{0.76, 0.62, 0.34}
		pal.brassRough = 0.24
		pal.glassRGB = [3]float64{0.26, 0.64, 0.82}
		pal.glassAlpha = 0.42
		if openFrac > 0.05 {
			pal.indRGB = [3]float64{0.18, 0.96, 0.62}
			pal.indEmissive = [3]float32{0.22, 1.60, 0.95}
		} else {
			pal.indRGB = [3]float64{0.16, 0.78, 1.0}
			pal.indEmissive = [3]float32{0.20, 1.30, 1.85}
		}
		pal.bcnRGB = [3]float64{1.0, 0.54, 0.12}
		pal.bcnEmissive = [3]float32{1.75, 0.75, 0.12}
	}

	return pal
}

func malkdBlendRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0]*(1-t) + b[0]*t,
		a[1]*(1-t) + b[1]*t,
		a[2]*(1-t) + b[2]*t,
	}
}

func malkdSRGBToLinear(rgb [3]float64, alpha float64) math3d.Vec4 {
	conv := func(c float64) float32 {
		if c <= 0 {
			return 0
		}
		if c >= 1 {
			return 1
		}
		if c <= 0.04045 {
			return float32(c / 12.92)
		}
		return float32(math.Pow((c+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{X: conv(rgb[0]), Y: conv(rgb[1]), Z: conv(rgb[2]), W: float32(alpha)}
}

func malkdCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

// --- Shared Hardware Sub-Assemblies ---

// malkdAddHazardStripes places alternating yellow and dark caution bars along X.
func malkdAddHazardStripes(bs *malkdBufSet, x0, x1, cy, cz, h, thick float64, count int) {
	if count < 2 || x1 <= x0+malkdEps {
		return
	}
	step := (x1 - x0) / float64(count)
	for i := 0; i < count; i++ {
		cx := x0 + (float64(i)+0.5)*step
		if i%2 == 0 {
			bs.hazardYellow.addBox(cx, cy, cz, step*0.92, h, thick)
		} else {
			bs.darkGasket.addBox(cx, cy, cz, step*0.92, h, thick)
		}
	}
}

// malkdAddKeypadConsole mounts a wall-side pressurized access keypad & status box.
func malkdAddKeypadConsole(bs *malkdBufSet, cx, cy, zFront, scale float64, lit bool) {
	bw := 0.20 * scale
	bh := 0.34 * scale
	bd := 0.065 * scale
	cz := zFront + bd*0.5

	// Armored outer housing
	bs.accentTrim.addBeveledBox(cx, cy, cz, bw, bh, bd, 0.012*scale)
	// Gasket mounting plate
	bs.darkGasket.addBox(cx, cy, zFront+0.008*scale, bw*1.08, bh*1.06, 0.016*scale)

	faceZ := zFront + bd
	// Upper status screen recess
	scrW := bw * 0.70
	scrH := bh * 0.24
	scrY := cy + bh*0.24
	bs.darkGasket.addBox(cx, scrY, faceZ+0.003*scale, scrW, scrH, 0.006*scale)
	if lit {
		bs.indicatorLit.addBox(cx, scrY, faceZ+0.008*scale, scrW*0.86, scrH*0.76, 0.006*scale)
	}

	// 3x3 tactile keypad button grid
	btnSize := bw * 0.14
	for row := 0; row < 3; row++ {
		for col := 0; col < 3; col++ {
			bx := cx + float64(col-1)*bw*0.21
			by := cy - bh*0.04 - float64(row)*bh*0.12
			bs.chrome.addBox(bx, by, faceZ+0.006*scale, btnSize, btnSize*0.85, 0.012*scale)
		}
	}

	// Bottom card-reader / pressure-override slot
	bs.darkGasket.addBox(cx, cy-bh*0.40, faceZ+0.004*scale, bw*0.64, bh*0.06, 0.008*scale)
	if lit {
		bs.indicatorLit.addBox(cx+bw*0.26, cy+bh*0.41, faceZ+0.007*scale, bw*0.16, bh*0.04, 0.007*scale)
	}
}

// malkdAddHazardBeacon places a caged overhead hazard warning beacon resting on yBase.
func malkdAddHazardBeacon(bs *malkdBufSet, cx, yBase, cz, radius, height float64, lit bool) {
	baseH := height * 0.28
	domeH := height - baseH

	// Mounting base collar
	bs.accentTrim.addCylinderBetween(
		malkdVec3{cx, yBase, cz},
		malkdVec3{cx, yBase + baseH, cz},
		radius*1.12, 14,
	)
	bs.darkGasket.addCylinderBetween(
		malkdVec3{cx, yBase, cz},
		malkdVec3{cx, yBase + baseH*0.25, cz},
		radius*1.20, 14,
	)

	// Glass outer lens dome
	bs.glass.addDomeY(cx, yBase+baseH, cz, radius*0.92, domeH, 6, 14)

	// Emissive internal bulb core when lit
	if lit {
		bs.beaconLit.addDomeY(cx, yBase+baseH+domeH*0.05, cz, radius*0.62, domeH*0.76, 5, 12)
	} else {
		bs.chrome.addCylinderBetween(
			malkdVec3{cx, yBase + baseH, cz},
			malkdVec3{cx, yBase + baseH + domeH*0.55, cz},
			radius*0.28, 10,
		)
	}

	// Protective 4-rib wire guard cage
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := malkdVec3{cx + radius*1.04*ca, yBase + baseH, cz + radius*1.04*sa}
		p1 := malkdVec3{cx + radius*0.95*ca, yBase + baseH + domeH*0.68, cz + radius*0.95*sa}
		p2 := malkdVec3{cx, yBase + height, cz}
		bs.accentTrim.addCylinderBetween(p0, p1, radius*0.08, 6)
		bs.accentTrim.addCylinderBetween(p1, p2, radius*0.08, 6)
	}
}

// --- Style 1: Sci-Fi Split-Sliding Starship Airlock Door ---

func malkdBuildStarship(bs *malkdBufSet, opts malkdOptions, rng *rand.Rand) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	unit := math.Min(w, h) / 2.6

	// Frame proportions
	beaconAllowance := math.Min(0.16*unit, h*0.08)
	frameTopY := h - beaconAllowance
	sillH := math.Max(0.11*unit, h*0.045)
	jambW := math.Max(0.26*unit, w*0.13)
	lintelH := math.Max(0.24*unit, frameTopY*0.11)

	openX0 := -w*0.5 + jambW
	openX1 := w*0.5 - jambW
	openW := openX1 - openX0
	openY0 := sillH
	openY1 := frameTopY - lintelH
	openH := openY1 - openY0
	openCY := (openY0 + openY1) * 0.5

	// 1. Heavy threshold deck sill (grounded at y = 0)
	bs.frameHull.addBox(0, sillH*0.5, 0, w, sillH, d)
	// Recessed center floor guide track groove
	bs.darkGasket.addBox(0, sillH+0.008*unit, 0, openW*1.04, 0.016*unit, d*0.24)
	// Threshold drainage grate bars
	grateCount := 7 + rng.Intn(3)
	for i := 0; i < grateCount; i++ {
		t := (float64(i) + 0.5) / float64(grateCount)
		gx := openX0 + t*openW
		bs.chrome.addBox(gx, sillH+0.004*unit, d*0.28, 0.03*unit, 0.014*unit, d*0.18)
		bs.chrome.addBox(gx, sillH+0.004*unit, -d*0.28, 0.03*unit, 0.014*unit, d*0.18)
	}
	// Front & back hazard caution stripes on threshold
	stripeCount := 8 + 2*rng.Intn(2)
	malkdAddHazardStripes(bs, openX0, openX1, sillH*0.55, d*0.5+0.008*unit, sillH*0.56, 0.016*unit, stripeCount)
	malkdAddHazardStripes(bs, openX0, openX1, sillH*0.55, -d*0.5-0.008*unit, sillH*0.56, 0.016*unit, stripeCount)

	// 2. Left & right armored side jamb housings + pocket recesses
	jambH := frameTopY - sillH
	jambCY := sillH + jambH*0.5
	for _, side := range []float64{-1, 1} {
		jx := side * (w*0.5 - jambW*0.5)
		bs.frameHull.addBeveledBox(jx, jambCY, 0, jambW, jambH, d, 0.03*unit)
		// Front and back armored flange collars
		bs.accentTrim.addBox(jx, jambCY, d*0.5-0.03*unit, jambW*0.90, jambH*0.92, 0.07*unit)
		bs.accentTrim.addBox(jx, jambCY, -d*0.5+0.03*unit, jambW*0.90, jambH*0.92, 0.07*unit)
		// Outer bumper guard blocks near base
		bs.hazardYellow.addBox(side*(w*0.5-jambW*0.48), sillH+0.20*unit, d*0.5+0.018*unit, jambW*0.58, 0.12*unit, 0.036*unit)
		bs.hazardYellow.addBox(side*(w*0.5-jambW*0.48), sillH+0.20*unit, -d*0.5-0.018*unit, jambW*0.58, 0.12*unit, 0.036*unit)
	}

	// 3. Overhead lintel beam & chamfered octagonal corner gussets
	lintelCY := frameTopY - lintelH*0.5
	bs.frameHull.addBeveledBox(0, lintelCY, 0, w, lintelH, d, 0.035*unit)
	bs.accentTrim.addBox(0, openY1+0.03*unit, 0, openW+0.06*unit, 0.06*unit, d*0.86)

	chamfer := math.Min(openW, openH) * 0.14
	for _, side := range []float64{-1, 1} {
		cx0 := side * (openW * 0.5)
		cx1 := side * (openW*0.5 - chamfer)
		var pts [][2]float64
		if side < 0 {
			pts = [][2]float64{{cx0, openY1 - chamfer}, {cx1, openY1}, {cx0, openY1}}
		} else {
			pts = [][2]float64{{cx0, openY1 - chamfer}, {cx0, openY1}, {cx1, openY1}}
		}
		bs.accentTrim.addPolyExtrudeZ(pts, -d*0.46, d*0.46)
	}

	// 4. Heavy compression gaskets lining the perimeter jambs & lintel
	gaskT := 0.045 * unit
	gaskD := d * 0.76
	bs.darkGasket.addBox(openX0+gaskT*0.5, openCY, 0, gaskT, openH, gaskD)
	bs.darkGasket.addBox(openX1-gaskT*0.5, openCY, 0, gaskT, openH, gaskD)
	bs.darkGasket.addBox(0, openY1-gaskT*0.5, 0, openW, gaskT, gaskD)

	// 5. Overhead pneumatic manifold pipe & hex bolts around the frame face
	pipeY := frameTopY - lintelH*0.36
	pipeR := 0.028 * unit
	bs.chrome.addCylinderBetween(
		malkdVec3{-w * 0.42, pipeY, d*0.5 + pipeR*1.4},
		malkdVec3{w * 0.42, pipeY, d*0.5 + pipeR*1.4},
		pipeR, 12,
	)
	for _, bx := range []float64{-w * 0.32, 0, w * 0.32} {
		bs.brass.addCylinderBetween(
			malkdVec3{bx - 0.03*unit, pipeY, d*0.5 + pipeR*1.4},
			malkdVec3{bx + 0.03*unit, pipeY, d*0.5 + pipeR*1.4},
			pipeR*1.38, 12,
		)
	}
	boltRot := rng.Float64() * math.Pi / 3.0
	for i := 0; i < 6; i++ {
		by := sillH + (float64(i)+0.5)/6.0*jambH
		for _, side := range []float64{-1, 1} {
			bx := side * (w*0.5 - jambW*0.24)
			bs.chrome.addHexBoltZ(bx, by, d*0.5+0.002*unit, 0.022*unit, 0.020*unit, boltRot+float64(i)*0.2)
			bs.chrome.addHexBoltZ(bx, by, -d*0.5-0.022*unit, 0.022*unit, 0.020*unit, boltRot+float64(i)*0.2)
		}
	}

	// 6. Split-sliding armored door leaves with chevron seam, porthole viewports & hydraulic pistons
	leafW := openW * 0.5
	leafH := openH - gaskT*0.6
	leafThick := math.Min(d*0.36, 0.22*unit)
	maxSlide := leafW * 0.78
	slide := opts.Open * maxSlide

	for _, side := range []float64{-1, 1} {
		// Leaf center X slides outward into the side pocket housing
		leafCX := side * (leafW*0.5 + slide)
		// Clamp visible leaf width slightly so it stays inside outer frame bounds
		visHalfX := w*0.5 - 0.02*unit
		minX := leafCX - leafW*0.5
		maxX := leafCX + leafW*0.5
		if minX < -visHalfX {
			minX = -visHalfX
		}
		if maxX > visHalfX {
			maxX = visHalfX
		}
		curW := maxX - minX
		if curW < 0.05*unit {
			continue
		}
		curCX := (minX + maxX) * 0.5

		// Primary armored leaf slab
		bs.doorArmor.addBeveledBox(curCX, openCY, 0, curW, leafH, leafThick, 0.022*unit)

		// Center mating gasket strip on inner edge
		innerEdgeX := curCX - side*(curW*0.5)
		bs.darkGasket.addBox(innerEdgeX+side*0.015*unit, openCY, 0, 0.03*unit, leafH*0.98, leafThick*0.86)

		// Interlocking chevron locking tooth at mid-height on inner edge
		toothY := openCY + side*0.14*unit
		bs.accentTrim.addBox(innerEdgeX+side*0.03*unit, toothY, 0, 0.06*unit, 0.16*unit, leafThick*1.08)

		// Recessed structural armor panels (upper and lower) on both faces
		if curW > 0.22*unit {
			panelW := curW * 0.68
			for _, zSign := range []float64{-1, 1} {
				pz := zSign * (leafThick*0.5 + 0.012*unit)
				// Lower blast plate
				bs.accentTrim.addBeveledBox(curCX, openY0+leafH*0.24, pz, panelW, leafH*0.34, 0.024*unit, 0.008*unit)
				// Diagonal stiffening rib
				bs.accentTrim.addBox(curCX, openY0+leafH*0.47, pz, panelW*0.92, 0.045*unit, 0.026*unit)
			}

			// Reinforced circular porthole viewport in upper half of each leaf
			vpY := openY0 + leafH*0.72
			vpR := math.Min(curW*0.26, leafH*0.12)
			if vpR > 0.05*unit {
				bs.accentTrim.addHollowRingZ(curCX, vpY, leafThick*0.5+0.014*unit, vpR*0.78, vpR*1.12, 0.028*unit, 16)
				bs.accentTrim.addHollowRingZ(curCX, vpY, -leafThick*0.5-0.014*unit, vpR*0.78, vpR*1.12, 0.028*unit, 16)
				bs.darkGasket.addHollowRingZ(curCX, vpY, 0, vpR*0.74, vpR*0.82, leafThick*1.04, 16)
				// Reinforced laminated glass disk
				bs.glass.addCylinderBetween(
					malkdVec3{curCX, vpY, -leafThick * 0.24},
					malkdVec3{curCX, vpY, leafThick * 0.24},
					vpR*0.75, 16,
				)
				// 6 bezel bolts around front porthole
				for bi := 0; bi < 6; bi++ {
					ang := float64(bi)/6.0*2.0*math.Pi + 0.3
					bx := curCX + vpR*0.96*math.Cos(ang)
					by := vpY + vpR*0.96*math.Sin(ang)
					bs.chrome.addHexBoltZ(bx, by, leafThick*0.5+0.024*unit, 0.012*unit, 0.012*unit, ang)
				}
			}
		}

		// Dual horizontal hydraulic actuator pistons linking jamb to leaf
		for _, py := range []float64{openY0 + leafH*0.22, openY0 + leafH*0.82} {
			anchorX := side * (openW*0.5 - 0.02*unit)
			attachX := curCX + side*(curW*0.22)
			for _, zSign := range []float64{-1, 1} {
				pz := zSign * (leafThick*0.5 + 0.048*unit)
				// Outer hydraulic cylinder barrel anchored at jamb
				midX := anchorX + (attachX-anchorX)*0.48
				bs.accentTrim.addCylinderBetween(
					malkdVec3{anchorX, py, pz},
					malkdVec3{midX, py, pz},
					0.032*unit, 10,
				)
				// Chrome piston rod extending to door leaf bracket
				bs.chrome.addCylinderBetween(
					malkdVec3{midX, py, pz},
					malkdVec3{attachX, py, pz},
					0.018*unit, 10,
				)
				// Brass hydraulic fitting collar
				bs.brass.addCylinderBetween(
					malkdVec3{midX - side*0.015*unit, py, pz},
					malkdVec3{midX + side*0.015*unit, py, pz},
					0.038*unit, 10,
				)
			}
		}
	}

	// 7. Wall-mounted access keypad console & overhead status indicator bar + hazard beacon
	kpX := w*0.5 - jambW*0.5
	kpY := sillH + openH*0.52
	malkdAddKeypadConsole(bs, kpX, kpY, d*0.5, unit, opts.Lit)

	// Overhead status bar housing
	barW := openW * 0.56
	barH := 0.065 * unit
	barY := openY1 + lintelH*0.42
	for _, zSign := range []float64{-1, 1} {
		bz := zSign * (d*0.5 + 0.012*unit)
		bs.darkGasket.addBox(0, barY, bz, barW, barH, 0.024*unit)
		if opts.Lit {
			bs.indicatorLit.addBox(0, barY, bz+zSign*0.012*unit, barW*0.88, barH*0.58, 0.014*unit)
		}
	}

	// Overhead caged hazard beacon on top of lintel (within total height h)
	malkdAddHazardBeacon(bs, 0, frameTopY, 0, 0.095*unit, beaconAllowance, opts.Lit)
}

// --- Style 2: Submarine Wheel-Dogged Pressure Bulkhead Door ---

func malkdBuildSubmarine(bs *malkdBufSet, opts malkdOptions, rng *rand.Rand) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	unit := math.Min(w, h) / 2.6

	beaconAllowance := math.Min(0.15*unit, h*0.075)
	frameTopY := h - beaconAllowance
	coamingH := math.Max(0.24*unit, h*0.10) // High flood-proof submarine sill
	jambW := math.Max(0.28*unit, w*0.14)
	lintelH := math.Max(0.24*unit, frameTopY*0.11)

	openX0 := -w*0.5 + jambW
	openX1 := w*0.5 - jambW
	openW := openX1 - openX0
	openY0 := coamingH
	openY1 := frameTopY - lintelH
	openH := openY1 - openY0
	openCY := (openY0 + openY1) * 0.5

	// 1. Heavy welded marine bulkhead surround & flood coaming sill (grounded at y = 0)
	bs.frameHull.addBox(0, coamingH*0.5, 0, w, coamingH, d)
	bs.frameHull.addBox(0, frameTopY-lintelH*0.5, 0, w, lintelH, d)
	jambH := frameTopY - coamingH - lintelH
	bs.frameHull.addBox(-w*0.5+jambW*0.5, openCY, 0, jambW, jambH, d)
	bs.frameHull.addBox(w*0.5-jambW*0.5, openCY, 0, jambW, jambH, d)

	// Raised step-over brass/steel anti-slip tread plate on flood coaming
	bs.accentTrim.addBox(0, coamingH+0.012*unit, 0, openW*1.02, 0.024*unit, d*0.92)
	malkdAddHazardStripes(bs, openX0, openX1, coamingH*0.48, d*0.5+0.008*unit, coamingH*0.36, 0.016*unit, 8)
	malkdAddHazardStripes(bs, openX0, openX1, coamingH*0.48, -d*0.5-0.008*unit, coamingH*0.36, 0.016*unit, 8)

	// Rounded inner coaming corner fillets (characteristic submarine rounded doorway)
	filletR := math.Min(openW, openH) * 0.16
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			cx := sx * (openW*0.5 - filletR*0.35)
			cy := openCY + sy*(openH*0.5-filletR*0.35)
			bs.accentTrim.addBox(cx, cy, 0, filletR*0.70, filletR*0.70, d*0.90)
		}
	}

	// Protruding knife-edge coaming lip & continuous neoprene gasket seal ring
	lipD := d*0.5 + 0.04*unit
	gaskT := 0.042 * unit
	bs.darkGasket.addBox(openX0+gaskT*0.5, openCY, lipD*0.55, gaskT, openH, d*0.55)
	bs.darkGasket.addBox(openX1-gaskT*0.5, openCY, lipD*0.55, gaskT, openH, d*0.55)
	bs.darkGasket.addBox(0, openY0+gaskT*0.5, lipD*0.55, openW, gaskT, d*0.55)
	bs.darkGasket.addBox(0, openY1-gaskT*0.5, lipD*0.55, openW, gaskT, d*0.55)

	// Perimeter weld-flange rivets/hex bolts on both bulkhead faces
	boltRot := rng.Float64() * math.Pi / 3.0
	for i := 0; i < 8; i++ {
		by := 0.10*unit + (float64(i)+0.5)/8.0*(frameTopY-0.20*unit)
		for _, side := range []float64{-1, 1} {
			bx := side * (w*0.5 - jambW*0.30)
			bs.chrome.addHexBoltZ(bx, by, d*0.5, 0.020*unit, 0.020*unit, boltRot+float64(i)*0.15)
			bs.chrome.addHexBoltZ(bx, by, -d*0.5-0.020*unit, 0.020*unit, 0.020*unit, boltRot+float64(i)*0.15)
		}
	}
	for i := 0; i < 6; i++ {
		bx := openX0 + (float64(i)+0.5)/6.0*openW
		bs.chrome.addHexBoltZ(bx, frameTopY-lintelH*0.32, d*0.5, 0.020*unit, 0.020*unit, boltRot)
		bs.chrome.addHexBoltZ(bx, frameTopY-lintelH*0.32, -d*0.5-0.020*unit, 0.020*unit, 0.020*unit, boltRot)
	}

	// Fixed pintle hinge knuckles anchored to left jamb (-X)
	hingeX := openX0 - 0.045*unit
	hingeZ := d*0.5 + 0.06*unit
	hingeYs := []float64{openY0 + openH*0.24, openY0 + openH*0.76}
	for _, hy := range hingeYs {
		bs.accentTrim.addBox(hingeX-0.06*unit, hy, d*0.5+0.025*unit, 0.14*unit, 0.16*unit, 0.07*unit)
		bs.chrome.addCylinderBetween(
			malkdVec3{hingeX, hy - 0.11*unit, hingeZ},
			malkdVec3{hingeX, hy + 0.11*unit, hingeZ},
			0.028*unit, 12,
		)
	}

	// Right jamb pressure gauge, dogging keeper lugs, and status keypad box
	gaugeX := w*0.5 - jambW*0.52
	gaugeY := openY0 + openH*0.74
	gaugeR := math.Min(jambW*0.34, 0.11*unit)
	bs.brass.addCylinderBetween(
		malkdVec3{gaugeX, gaugeY, d * 0.5},
		malkdVec3{gaugeX, gaugeY, d*0.5 + 0.045*unit},
		gaugeR, 16,
	)
	bs.glass.addCylinderBetween(
		malkdVec3{gaugeX, gaugeY, d*0.5 + 0.042*unit},
		malkdVec3{gaugeX, gaugeY, d*0.5 + 0.052*unit},
		gaugeR*0.82, 16,
	)
	// Pressure gauge conduit pipe down to keypad
	malkdAddKeypadConsole(bs, gaugeX, openY0+openH*0.44, d*0.5, unit*0.90, opts.Lit)
	bs.chrome.addCylinderBetween(
		malkdVec3{gaugeX, gaugeY - gaugeR, d*0.5 + 0.024*unit},
		malkdVec3{gaugeX, openY0 + openH*0.44 + 0.16*unit, d*0.5 + 0.024*unit},
		0.014*unit, 8,
	)

	// Overhead caged marine bulkhead warning lamp
	malkdAddHazardBeacon(bs, 0, frameTopY, 0, 0.09*unit, beaconAllowance, opts.Lit)

	// 2. Hinged submarine pressure door leaf (rotates around left hinge pivot as -open increases)
	swingAngle := opts.Open * (95.0 * math.Pi / 180.0)
	bs.setPivotY(hingeX, hingeZ, swingAngle)
	defer bs.clearPivot()

	leafW := openW + 0.06*unit
	leafH := openH + 0.06*unit
	leafThick := math.Min(d*0.28, 0.14*unit)
	leafZ := d*0.5 + leafThick*0.5 + 0.015*unit
	leafFrontZ := leafZ + leafThick*0.5

	// Main dished/beveled pressure bulkhead door leaf
	bs.doorArmor.addBeveledBox(0, openCY, leafZ, leafW, leafH, leafThick, 0.032*unit)
	// Rear perimeter compression gasket ring on back face of door
	bs.darkGasket.addBox(0, openY0+0.02*unit, leafZ-leafThick*0.5-0.012*unit, leafW*0.94, 0.04*unit, 0.024*unit)
	bs.darkGasket.addBox(0, openY1-0.02*unit, leafZ-leafThick*0.5-0.012*unit, leafW*0.94, 0.04*unit, 0.024*unit)

	// Hinge straps linking door leaf to left hinge knuckles
	for _, hy := range hingeYs {
		bs.accentTrim.addBox(-leafW*0.36, hy, leafFrontZ+0.015*unit, leafW*0.34, 0.085*unit, 0.035*unit)
		bs.accentTrim.addCylinderBetween(
			malkdVec3{hingeX, hy - 0.055*unit, hingeZ},
			malkdVec3{hingeX, hy + 0.055*unit, hingeZ},
			0.042*unit, 12,
		)
	}

	// Horizontal reinforcement ribs across lower & mid door leaf
	bs.accentTrim.addBox(0, openY0+leafH*0.22, leafFrontZ+0.014*unit, leafW*0.84, 0.055*unit, 0.028*unit)
	bs.accentTrim.addBox(0, openY0+leafH*0.54, leafFrontZ+0.014*unit, leafW*0.84, 0.055*unit, 0.028*unit)

	// Reinforced circular marine porthole viewport in upper half of door
	vpY := openY0 + leafH*0.76
	vpR := math.Min(leafW*0.22, leafH*0.14)
	bs.brass.addHollowRingZ(0, vpY, leafFrontZ+0.022*unit, vpR*0.78, vpR*1.16, 0.044*unit, 20)
	bs.brass.addHollowRingZ(0, vpY, leafZ-leafThick*0.5-0.015*unit, vpR*0.78, vpR*1.12, 0.030*unit, 20)
	bs.darkGasket.addHollowRingZ(0, vpY, leafZ, vpR*0.74, vpR*0.82, leafThick*1.06, 20)
	bs.glass.addCylinderBetween(
		malkdVec3{0, vpY, leafZ - leafThick*0.25},
		malkdVec3{0, vpY, leafZ + leafThick*0.25},
		vpR*0.75, 20,
	)
	for bi := 0; bi < 8; bi++ {
		ang := float64(bi)/8.0*2.0*math.Pi + 0.2
		bx := vpR * 0.98 * math.Cos(ang)
		by := vpY + vpR*0.98*math.Sin(ang)
		bs.chrome.addHexBoltZ(bx, by, leafFrontZ+0.040*unit, 0.014*unit, 0.016*unit, ang)
	}

	// Quick-acting central brass handwheel + radial linkage rods + 6 perimeter locking dogs
	wheelY := openY0 + leafH*0.40
	wheelR := math.Min(leafW*0.25, leafH*0.15)
	wheelZ := leafFrontZ + 0.13*unit
	wheelSpin := opts.Open * math.Pi * 1.5

	// Central gearbox housing & spindle shaft
	bs.accentTrim.addCylinderBetween(
		malkdVec3{0, wheelY, leafFrontZ},
		malkdVec3{0, wheelY, leafFrontZ + 0.055*unit},
		wheelR*0.34, 14,
	)
	bs.chrome.addCylinderBetween(
		malkdVec3{0, wheelY, leafFrontZ + 0.04*unit},
		malkdVec3{0, wheelY, wheelZ + 0.035*unit},
		0.030*unit, 12,
	)
	// Brass handwheel rim & 6 radial spokes
	bs.brass.addTorusZ(0, wheelY, wheelZ, wheelR, 0.024*unit, 24, 10)
	bs.brass.addCylinderBetween(
		malkdVec3{0, wheelY, wheelZ - 0.028*unit},
		malkdVec3{0, wheelY, wheelZ + 0.032*unit},
		0.052*unit, 12,
	)
	for si := 0; si < 6; si++ {
		ang := wheelSpin + float64(si)/6.0*2.0*math.Pi
		spEnd := malkdVec3{wheelR * math.Cos(ang), wheelY + wheelR*math.Sin(ang), wheelZ}
		bs.brass.addCylinderBetween(malkdVec3{0, wheelY, wheelZ}, spEnd, 0.017*unit, 8)
	}

	// 6 perimeter dogging clamps (3 on right edge, 2 on top/bottom, 1 on left-mid) with linkage rods
	dogRetract := opts.Open * 0.055 * unit
	dogPositions := [][3]float64{
		{leafW*0.48 - dogRetract, openY0 + leafH*0.20, 1},
		{leafW*0.48 - dogRetract, openY0 + leafH*0.50, 1},
		{leafW*0.48 - dogRetract, openY0 + leafH*0.80, 1},
		{0, openY0 + leafH*0.95 - dogRetract, 0},
		{0, openY0 + leafH*0.05 + dogRetract, 0},
		{-leafW*0.48 + dogRetract, openY0 + leafH*0.50, -1},
	}
	rodZ := leafFrontZ + 0.036*unit
	for _, dp := range dogPositions {
		bs.chrome.addCylinderBetween(
			malkdVec3{0, wheelY, rodZ},
			malkdVec3{dp[0], dp[1], rodZ},
			0.014*unit, 8,
		)
		// Brass locking dog wedge
		bs.brass.addBeveledBox(dp[0], dp[1], rodZ, 0.095*unit, 0.060*unit, 0.048*unit, 0.010*unit)
	}
}

// --- Style 3: Heavy Bunker Blast Vault Door ---

func malkdBuildBunker(bs *malkdBufSet, opts malkdOptions, rng *rand.Rand) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	unit := math.Min(w, h) / 2.6

	beaconAllowance := math.Min(0.16*unit, h*0.08)
	frameTopY := h - beaconAllowance
	sillH := math.Max(0.14*unit, h*0.055)
	jambW := math.Max(0.32*unit, w*0.16)
	lintelH := math.Max(0.28*unit, frameTopY*0.13)

	openX0 := -w*0.5 + jambW
	openX1 := w*0.5 - jambW
	openW := openX1 - openX0
	openY0 := sillH
	openY1 := frameTopY - lintelH
	openH := openY1 - openY0
	openCY := (openY0 + openY1) * 0.5

	// 1. Massive beveled bunker bulkhead frame & stepped blast jambs (grounded at y = 0)
	bs.frameHull.addBeveledBox(0, sillH*0.5, 0, w, sillH, d, 0.025*unit)
	bs.frameHull.addBeveledBox(0, frameTopY-lintelH*0.5, 0, w, lintelH, d, 0.035*unit)
	jambH := frameTopY - sillH - lintelH
	for _, side := range []float64{-1, 1} {
		jx := side * (w*0.5 - jambW*0.5)
		bs.frameHull.addBeveledBox(jx, openCY, 0, jambW, jambH, d, 0.032*unit)
		// Heavy bolted armor anchor plates on front & back
		bs.accentTrim.addBox(jx, openCY, d*0.5-0.02*unit, jambW*0.84, jambH*0.92, 0.05*unit)
		bs.accentTrim.addBox(jx, openCY, -d*0.5+0.02*unit, jambW*0.84, jambH*0.92, 0.05*unit)
	}

	// Stepped blast-seal gasket perimeter lining
	gaskT := 0.055 * unit
	bs.darkGasket.addBox(openX0+gaskT*0.5, openCY, 0, gaskT, openH, d*0.72)
	bs.darkGasket.addBox(openX1-gaskT*0.5, openCY, 0, gaskT, openH, d*0.72)
	bs.darkGasket.addBox(0, openY1-gaskT*0.5, 0, openW, gaskT, d*0.72)
	bs.darkGasket.addBox(0, openY0+gaskT*0.4, 0, openW, gaskT*0.8, d*0.72)

	// Caution chevron hazard stripes along lintel and threshold
	stripeCount := 8 + 2*rng.Intn(2)
	malkdAddHazardStripes(bs, openX0, openX1, sillH*0.52, d*0.5+0.008*unit, sillH*0.52, 0.016*unit, stripeCount)
	malkdAddHazardStripes(bs, openX0, openX1, frameTopY-lintelH*0.74, d*0.5+0.008*unit, lintelH*0.24, 0.016*unit, stripeCount)

	// Heavy hex anchor bolts along both jambs
	boltRot := rng.Float64() * math.Pi / 3.0
	for i := 0; i < 6; i++ {
		by := openY0 + (float64(i)+0.5)/6.0*openH
		for _, side := range []float64{-1, 1} {
			bx := side * (w*0.5 - jambW*0.25)
			bs.chrome.addHexBoltZ(bx, by, d*0.5+0.004*unit, 0.028*unit, 0.026*unit, boltRot+float64(i)*0.25)
			bs.chrome.addHexBoltZ(bx, by, -d*0.5-0.030*unit, 0.028*unit, 0.026*unit, boltRot+float64(i)*0.25)
		}
	}

	// Massive triple-knuckle industrial barrel hinges on left jamb (-X)
	hingeX := openX0 - 0.065*unit
	hingeZ := d*0.5 + 0.08*unit
	hingeYs := []float64{openY0 + openH*0.20, openCY, openY0 + openH*0.80}
	for _, hy := range hingeYs {
		bs.accentTrim.addBeveledBox(hingeX-0.06*unit, hy, d*0.5+0.035*unit, 0.16*unit, 0.18*unit, 0.09*unit, 0.012*unit)
		bs.chrome.addCylinderBetween(
			malkdVec3{hingeX, hy - 0.12*unit, hingeZ},
			malkdVec3{hingeX, hy + 0.12*unit, hingeZ},
			0.038*unit, 14,
		)
	}

	// Right jamb biometric/keypad console + twin overhead hazard beacons
	kpX := w*0.5 - jambW*0.50
	malkdAddKeypadConsole(bs, kpX, openY0+openH*0.50, d*0.5, unit, opts.Lit)
	malkdAddHazardBeacon(bs, -openW*0.32, frameTopY, 0, 0.09*unit, beaconAllowance, opts.Lit)
	malkdAddHazardBeacon(bs, openW*0.32, frameTopY, 0, 0.09*unit, beaconAllowance, opts.Lit)

	// 2. Massive monolithic hinged blast vault door leaf
	swingAngle := opts.Open * (90.0 * math.Pi / 180.0)
	bs.setPivotY(hingeX, hingeZ, swingAngle)
	defer bs.clearPivot()

	leafW := openW + 0.04*unit
	leafH := openH + 0.04*unit
	leafThick := math.Min(d*0.42, 0.24*unit)
	leafZ := d*0.5 + leafThick*0.5 + 0.01*unit
	leafFrontZ := leafZ + leafThick*0.5

	// Monolithic beveled vault blast slab
	bs.doorArmor.addBeveledBox(0, openCY, leafZ, leafW, leafH, leafThick, 0.042*unit)

	// Stepped inner blast plug on back face of door
	bs.accentTrim.addBeveledBox(0, openCY, leafZ-leafThick*0.5-0.04*unit, openW*0.92, openH*0.92, 0.08*unit, 0.02*unit)

	// Heavy hinge arms bolted across left side of door face
	for _, hy := range hingeYs {
		bs.accentTrim.addBeveledBox(-leafW*0.32, hy, leafFrontZ+0.02*unit, leafW*0.38, 0.10*unit, 0.045*unit, 0.010*unit)
		bs.accentTrim.addCylinderBetween(
			malkdVec3{hingeX, hy - 0.065*unit, hingeZ},
			malkdVec3{hingeX, hy + 0.065*unit, hingeZ},
			0.055*unit, 14,
		)
	}

	// Recessed armor ribs & blast plate framing
	bs.accentTrim.addBox(0, openY0+leafH*0.14, leafFrontZ+0.016*unit, leafW*0.86, 0.08*unit, 0.032*unit)
	bs.accentTrim.addBox(0, openY0+leafH*0.88, leafFrontZ+0.016*unit, leafW*0.86, 0.08*unit, 0.032*unit)

	// Reinforced rectangular armored vision slit / porthole viewport with protective bars
	vpY := openY0 + leafH*0.74
	vpW := leafW * 0.42
	vpH := leafH * 0.12
	bs.accentTrim.addBeveledBox(0, vpY, leafFrontZ+0.022*unit, vpW+0.10*unit, vpH+0.09*unit, 0.044*unit, 0.012*unit)
	bs.darkGasket.addBox(0, vpY, leafFrontZ+0.042*unit, vpW+0.02*unit, vpH+0.02*unit, 0.012*unit)
	bs.glass.addBox(0, vpY, leafFrontZ+0.046*unit, vpW, vpH, 0.016*unit)
	for bi := -1; bi <= 1; bi++ {
		bs.chrome.addCylinderBetween(
			malkdVec3{float64(bi) * vpW * 0.28, vpY - vpH*0.52, leafFrontZ + 0.056*unit},
			malkdVec3{float64(bi) * vpW * 0.28, vpY + vpH*0.52, leafFrontZ + 0.056*unit},
			0.012*unit, 8,
		)
	}

	// Central vault lockbox, 3-spoke crank wheel, dual hydraulic pistons, and 4 massive sliding deadbolts
	lockX := leafW * 0.06
	lockY := openY0 + leafH*0.44
	lockW := leafW * 0.34
	lockH := leafH * 0.26
	bs.accentTrim.addBeveledBox(lockX, lockY, leafFrontZ+0.032*unit, lockW, lockH, 0.065*unit, 0.014*unit)

	// 3-spoke heavy vault crank wheel
	wheelR := math.Min(leafW*0.18, leafH*0.11)
	wheelZ := leafFrontZ + 0.13*unit
	wheelSpin := opts.Open * math.Pi * 1.25
	bs.chrome.addCylinderBetween(
		malkdVec3{lockX, lockY, leafFrontZ + 0.05*unit},
		malkdVec3{lockX, lockY, wheelZ + 0.03*unit},
		0.034*unit, 12,
	)
	bs.brass.addTorusZ(lockX, lockY, wheelZ, wheelR, 0.026*unit, 20, 10)
	for si := 0; si < 3; si++ {
		ang := wheelSpin + float64(si)/3.0*2.0*math.Pi
		bs.brass.addCylinderBetween(
			malkdVec3{lockX, lockY, wheelZ},
			malkdVec3{lockX + wheelR*math.Cos(ang), lockY + wheelR*math.Sin(ang), wheelZ},
			0.022*unit, 8,
		)
	}

	// 4 massive horizontal steel locking deadbolts on right edge (retract when open > 0)
	retract := opts.Open * 0.12 * unit
	boltYs := []float64{
		openY0 + leafH*0.24,
		openY0 + leafH*0.38,
		openY0 + leafH*0.52,
		openY0 + leafH*0.66,
	}
	for _, by := range boltYs {
		xStart := leafW*0.32 - retract
		xEnd := leafW*0.56 - retract
		bs.chrome.addCylinderBetween(
			malkdVec3{xStart, by, leafZ},
			malkdVec3{xEnd, by, leafZ},
			0.032*unit, 12,
		)
		// Guide collar on door edge
		bs.brass.addCylinderBetween(
			malkdVec3{leafW * 0.44, by, leafZ},
			malkdVec3{leafW * 0.50, by, leafZ},
			0.044*unit, 12,
		)
	}

	// Dual heavy vertical hydraulic assist pistons flanking the lockbox
	for _, side := range []float64{-1, 1} {
		px := lockX + side*(lockW*0.66)
		pZ := leafFrontZ + 0.042*unit
		yBot := openY0 + leafH*0.20
		yMid := openY0 + leafH*0.44 + opts.Open*0.04*unit
		yTop := openY0 + leafH*0.62
		bs.accentTrim.addCylinderBetween(malkdVec3{px, yBot, pZ}, malkdVec3{px, yMid, pZ}, 0.032*unit, 10)
		bs.chrome.addCylinderBetween(malkdVec3{px, yMid, pZ}, malkdVec3{px, yTop, pZ}, 0.018*unit, 10)
	}
}

// --- Scene Assembly and GLB Export ---

func malkdBuild(opts malkdOptions) (*scenemodel.Built, malkdReport, error) {
	bs := malkdNewBufSet()
	rng := rand.New(rand.NewSource(opts.Seed))
	pal := malkdSelectPalette(opts.Style, opts.Material, opts.Open)

	switch opts.Style {
	case malkdStyleStarship:
		malkdBuildStarship(bs, opts, rng)
	case malkdStyleSubmarine:
		malkdBuildSubmarine(bs, opts, rng)
	case malkdStyleBunker:
		malkdBuildBunker(bs, opts, rng)
	default:
		return nil, malkdReport{}, fmt.Errorf("unknown style %q", opts.Style)
	}

	type malkdCandidate struct {
		buf *malkdMeshBuf
		mat scenemodel.Material
	}

	candidates := []malkdCandidate{
		{
			buf: &bs.frameHull,
			mat: scenemodel.Material{
				Name:      "airlock_frame_hull",
				BaseColor: malkdSRGBToLinear(pal.frameRGB, 1.0),
				Metallic:  pal.frameMetal,
				Roughness: pal.frameRough,
			},
		},
		{
			buf: &bs.doorArmor,
			mat: scenemodel.Material{
				Name:      "airlock_door_armor",
				BaseColor: malkdSRGBToLinear(pal.doorRGB, 1.0),
				Metallic:  pal.doorMetal,
				Roughness: pal.doorRough,
			},
		},
		{
			buf: &bs.accentTrim,
			mat: scenemodel.Material{
				Name:      "airlock_accent_trim",
				BaseColor: malkdSRGBToLinear(pal.trimRGB, 1.0),
				Metallic:  pal.trimMetal,
				Roughness: pal.trimRough,
			},
		},
		{
			buf: &bs.darkGasket,
			mat: scenemodel.Material{
				Name:      "airlock_dark_gasket",
				BaseColor: malkdSRGBToLinear([3]float64{0.10, 0.11, 0.12}, 1.0),
				Metallic:  0.04,
				Roughness: 0.84,
			},
		},
		{
			buf: &bs.chrome,
			mat: scenemodel.Material{
				Name:      "airlock_chrome_hardware",
				BaseColor: malkdSRGBToLinear([3]float64{0.80, 0.83, 0.86}, 1.0),
				Metallic:  0.92,
				Roughness: 0.22,
			},
		},
		{
			buf: &bs.brass,
			mat: scenemodel.Material{
				Name:      "airlock_brass_alloy",
				BaseColor: malkdSRGBToLinear(pal.brassRGB, 1.0),
				Metallic:  0.88,
				Roughness: pal.brassRough,
			},
		},
		{
			buf: &bs.hazardYellow,
			mat: scenemodel.Material{
				Name:      "airlock_hazard_yellow",
				BaseColor: malkdSRGBToLinear([3]float64{0.92, 0.72, 0.10}, 1.0),
				Metallic:  0.12,
				Roughness: 0.44,
			},
		},
		{
			buf: &bs.glass,
			mat: scenemodel.Material{
				Name:        "airlock_viewport_glass",
				BaseColor:   malkdSRGBToLinear(pal.glassRGB, pal.glassAlpha),
				Metallic:    0.10,
				Roughness:   0.08,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			buf: &bs.indicatorLit,
			mat: scenemodel.Material{
				Name:      "airlock_indicator_lit",
				BaseColor: malkdSRGBToLinear(pal.indRGB, 1.0),
				Metallic:  0.0,
				Roughness: 0.18,
				Emissive:  math3d.Vec3{X: pal.indEmissive[0], Y: pal.indEmissive[1], Z: pal.indEmissive[2]},
			},
		},
		{
			buf: &bs.beaconLit,
			mat: scenemodel.Material{
				Name:      "airlock_beacon_lit",
				BaseColor: malkdSRGBToLinear(pal.bcnRGB, 1.0),
				Metallic:  0.0,
				Roughness: 0.16,
				Emissive:  math3d.Vec3{X: pal.bcnEmissive[0], Y: pal.bcnEmissive[1], Z: pal.bcnEmissive[2]},
			},
		},
	}

	var parts []scenemodel.Part
	var matNames []string
	var bMin, bMax [3]float64
	hasBounds := false
	hasEmissive := false
	totalVerts := 0
	totalTris := 0

	for _, c := range candidates {
		if len(c.buf.positions) == 0 || len(c.buf.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		m := c.buf.mesh()
		parts = append(parts, scenemodel.Part{
			Mesh:       m,
			MeshID:     id,
			MaterialID: id,
			Material:   c.mat,
		})
		matNames = append(matNames, c.mat.Name)
		if c.mat.Emissive.X > 0 || c.mat.Emissive.Y > 0 || c.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
		for _, v := range m.Positions {
			pt := [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			if !hasBounds {
				bMin, bMax = pt, pt
				hasBounds = true
				continue
			}
			for axis := range 3 {
				if pt[axis] < bMin[axis] {
					bMin[axis] = pt[axis]
				}
				if pt[axis] > bMax[axis] {
					bMax[axis] = pt[axis]
				}
			}
		}
	}
	for axis := range 3 {
		bMin[axis] = malkdCleanZero(bMin[axis])
		bMax[axis] = malkdCleanZero(bMax[axis])
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("airlockdoor_" + opts.Style)
	root.AddChild(node)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{node.Name: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: node.Name,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := malkdReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Width:       malkdCleanZero(opts.Width),
		Depth:       malkdCleanZero(opts.Depth),
		Height:      malkdCleanZero(opts.Height),
		Open:        malkdCleanZero(opts.Open),
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func malkdWriteGLB(outPath string, opts malkdOptions) (malkdReport, error) {
	built, rep, err := malkdBuild(opts)
	if err != nil {
		return malkdReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return malkdReport{}, fmt.Errorf("gen mesh airlockdoor: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return malkdReport{}, fmt.Errorf("gen mesh airlockdoor: mkdir: %w", err)
	}
	if err := malkdWriteFileAtomic(outPath, glbBytes); err != nil {
		return malkdReport{}, fmt.Errorf("gen mesh airlockdoor: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func malkdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshairlockdoor-*.tmp")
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
