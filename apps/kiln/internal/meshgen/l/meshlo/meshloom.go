package meshlo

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
	mlomDefaultPreset     = "floor"
	mlomDefaultScale      = 1.0
	mlomDefaultBench      = true
	mlomDefaultClothColor = "crimson"
	mlomDefaultFinish     = "oak"
	mlomDefaultSeed       = int64(1)
)

var MeshloomCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshloom",
	Summary: "Generate procedural weaving loom GLBs (floor, tapestry, viking, industrial, tabletop, workshop), and a quilting frame, a silk loom and a pictorial tapestry loom",
	Define:  mlomDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"quilt-frame", "quilt"}, {"silk", "silk"}, {"tapestry-pictorial", "tapestry"}},
	Command: mslmCommand,
})

type mlomResult struct {
	clikit.Result
	Output     string     `json:"output"`
	Preset     string     `json:"preset"`
	Scale      float64    `json:"scale"`
	Bench      bool       `json:"bench"`
	ClothColor string     `json:"cloth_color"`
	Finish     string     `json:"finish"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"bounds_min"`
	BoundsMax  [3]float64 `json:"bounds_max"`
}

type mlomOptions struct {
	Preset     string
	Scale      float64
	Bench      bool
	ClothColor string
	Finish     string
	Seed       int64
}

type mlomReport struct {
	Output     string
	Preset     string
	Scale      float64
	Bench      bool
	ClothColor string
	Finish     string
	Seed       int64
	Vertices   int
	Triangles  int
	Submeshes  int
	BoundsMin  [3]float64
	BoundsMax  [3]float64
}

func mlomDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		preset     string
		scale      float64
		bench      bool
		clothColor string
		finish     string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mlomDefaultPreset, "loom `style`: floor, tapestry, viking, industrial, tabletop, or workshop")
	fs.Float64Var(&scale, "scale", mlomDefaultScale, "uniform output `scale` multiplier (> 0)")
	fs.BoolVar(&bench, "bench", mlomDefaultBench, "include weaver's wooden bench and yarn basket")
	fs.StringVar(&clothColor, "cloth-color", mlomDefaultClothColor, "woven cloth `color`: crimson, indigo, emerald, ochre, or linen")
	fs.StringVar(&finish, "finish", mlomDefaultFinish, "loom frame material `finish`: oak, walnut, weathered, or iron")
	fs.Int64Var(&seed, "seed", mlomDefaultSeed, "deterministic PRNG `seed` for subtle handcrafted variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh loom takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh loom needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "floor", "tapestry", "viking", "industrial", "tabletop", "workshop":
		default:
			return clikit.Usagef("-style must be floor, tapestry, viking, industrial, tabletop, or workshop, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		clothColor = strings.ToLower(strings.TrimSpace(clothColor))
		switch clothColor {
		case "crimson", "indigo", "emerald", "ochre", "linen":
		default:
			return clikit.Usagef("-cloth-color must be crimson, indigo, emerald, ochre, or linen, got %q", clothColor)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "oak", "walnut", "weathered", "iron":
		default:
			return clikit.Usagef("-finish must be oak, walnut, weathered, or iron, got %q", finish)
		}

		opts := mlomOptions{
			Preset:     preset,
			Scale:      scale,
			Bench:      bench,
			ClothColor: clothColor,
			Finish:     finish,
			Seed:       seed,
		}

		rep, err := mlomWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlomResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshloom"},
			Output:     rep.Output,
			Preset:     rep.Preset,
			Scale:      rep.Scale,
			Bench:      rep.Bench,
			ClothColor: rep.ClothColor,
			Finish:     rep.Finish,
			Seed:       rep.Seed,
			Vertices:   rep.Vertices,
			Triangles:  rep.Triangles,
			Submeshes:  rep.Submeshes,
			BoundsMin:  rep.BoundsMin,
			BoundsMax:  rep.BoundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, scale=%.2f, bench=%t, cloth=%s, finish=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Scale, rep.Bench, rep.ClothColor, rep.Finish, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mlomRNG is a deterministic splitmix64 PRNG for procedural loom variation.
type mlomRNG struct {
	state uint64
}

func mlomNewRNG(seed int64) *mlomRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x72a1c4b9d8e5f301
	}
	return &mlomRNG{state: s}
}

func (r *mlomRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mlomRNG) float32() float32 {
	return float32(r.nextU64()>>40) / float32(1<<24)
}

func (r *mlomRNG) rangeF32(lo, hi float32) float32 {
	return lo + (hi-lo)*r.float32()
}

// mlomMesh accumulates indexed triangle geometry for one material slot.
type mlomMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

// mlomParts groups geometry by material slot.
type mlomParts struct {
	frame    mlomMesh // Mortised oak/walnut/weathered timber or cast-iron loom frame & bench
	warp     mlomMesh // Taut pale linen/cotton warp threads & harness cords
	cloth    mlomMesh // Richly colored woven cloth / tapestry panel
	hardware mlomMesh // Boat shuttle, treadles, reed teeth, gears/pulleys, gold embroidery trim
	prop     mlomMesh // Wicker yarn basket, fired clay loom weights, or leather drive belt & punch cards
	yarn     mlomMesh // Complementary colored wool skeins & woven accent stripes
}

func mlomSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mlomAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mlomMul(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mlomCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mlomLen(a math3d.Vec3) float32 {
	return float32(math.Sqrt(float64(a.X*a.X + a.Y*a.Y + a.Z*a.Z)))
}

func mlomNorm(a math3d.Vec3) math3d.Vec3 {
	l := mlomLen(a)
	if l < 1e-7 {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{X: a.X / l, Y: a.Y / l, Z: a.Z / l}
}

func mlomBasis(axis math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	ax := mlomNorm(axis)
	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(ax.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1}
	}
	u := mlomNorm(mlomCross(ref, ax))
	v := mlomNorm(mlomCross(ax, u))
	return u, v
}

func (m *mlomMesh) addQuad(p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	n := mlomNorm(mlomCross(mlomSub(p1, p0), mlomSub(p2, p0)))
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2, p3)
	m.normals = append(m.normals, n, n, n, n)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: u0, Y: v0},
		math3d.Vec2{X: u1, Y: v0},
		math3d.Vec2{X: u1, Y: v1},
		math3d.Vec2{X: u0, Y: v1},
	)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mlomMesh) addBox(cx, cy, cz, sx, sy, sz float32) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(
		math3d.Vec3{X: x0, Y: y0, Z: z1},
		math3d.Vec3{X: x1, Y: y0, Z: z1},
		math3d.Vec3{X: x1, Y: y1, Z: z1},
		math3d.Vec3{X: x0, Y: y1, Z: z1},
		0, 0, sx, sy,
	)
	// -Z back
	m.addQuad(
		math3d.Vec3{X: x1, Y: y0, Z: z0},
		math3d.Vec3{X: x0, Y: y0, Z: z0},
		math3d.Vec3{X: x0, Y: y1, Z: z0},
		math3d.Vec3{X: x1, Y: y1, Z: z0},
		0, 0, sx, sy,
	)
	// +X right
	m.addQuad(
		math3d.Vec3{X: x1, Y: y0, Z: z1},
		math3d.Vec3{X: x1, Y: y0, Z: z0},
		math3d.Vec3{X: x1, Y: y1, Z: z0},
		math3d.Vec3{X: x1, Y: y1, Z: z1},
		0, 0, sz, sy,
	)
	// -X left
	m.addQuad(
		math3d.Vec3{X: x0, Y: y0, Z: z0},
		math3d.Vec3{X: x0, Y: y0, Z: z1},
		math3d.Vec3{X: x0, Y: y1, Z: z1},
		math3d.Vec3{X: x0, Y: y1, Z: z0},
		0, 0, sz, sy,
	)
	// +Y top
	m.addQuad(
		math3d.Vec3{X: x0, Y: y1, Z: z1},
		math3d.Vec3{X: x1, Y: y1, Z: z1},
		math3d.Vec3{X: x1, Y: y1, Z: z0},
		math3d.Vec3{X: x0, Y: y1, Z: z0},
		0, 0, sx, sz,
	)
	// -Y bottom
	m.addQuad(
		math3d.Vec3{X: x0, Y: y0, Z: z0},
		math3d.Vec3{X: x1, Y: y0, Z: z0},
		math3d.Vec3{X: x1, Y: y0, Z: z1},
		math3d.Vec3{X: x0, Y: y0, Z: z1},
		0, 0, sx, sz,
	)
}

func (m *mlomMesh) addOrientedBox(a, b math3d.Vec3, width, thick float32) {
	d := mlomSub(b, a)
	length := mlomLen(d)
	if length < 1e-5 {
		return
	}
	u, v := mlomBasis(d)
	hu := mlomMul(u, width*0.5)
	hv := mlomMul(v, thick*0.5)

	c0 := mlomAdd(mlomSub(a, hu), mlomMul(hv, -1))
	c1 := mlomAdd(mlomAdd(a, hu), mlomMul(hv, -1))
	c2 := mlomAdd(mlomAdd(a, hu), hv)
	c3 := mlomAdd(mlomSub(a, hu), hv)

	d0 := mlomAdd(mlomSub(b, hu), mlomMul(hv, -1))
	d1 := mlomAdd(mlomAdd(b, hu), mlomMul(hv, -1))
	d2 := mlomAdd(mlomAdd(b, hu), hv)
	d3 := mlomAdd(mlomSub(b, hu), hv)

	// 4 longitudinal faces
	m.addQuad(c0, c1, d1, d0, 0, 0, width, length)
	m.addQuad(c1, c2, d2, d1, 0, 0, thick, length)
	m.addQuad(c2, c3, d3, d2, 0, 0, width, length)
	m.addQuad(c3, c0, d0, d3, 0, 0, thick, length)
	// end caps
	m.addQuad(c3, c2, c1, c0, 0, 0, width, thick)
	m.addQuad(d0, d1, d2, d3, 0, 0, width, thick)
}

func (m *mlomMesh) addCylinder(a, b math3d.Vec3, r0, r1 float32, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	d := mlomSub(b, a)
	length := mlomLen(d)
	if length < 1e-5 {
		return
	}
	ax := mlomNorm(d)
	u, v := mlomBasis(ax)

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		dir := mlomAdd(mlomMul(u, ca), mlomMul(v, sa))
		p0 := mlomAdd(a, mlomMul(dir, r0))
		p1 := mlomAdd(b, mlomMul(dir, r1))
		// Approximate smooth normal taking taper slope into account.
		slope := (r0 - r1) / length
		n := mlomNorm(mlomAdd(dir, mlomMul(ax, slope)))
		m.positions = append(m.positions, p0, p1)
		m.normals = append(m.normals, n, n)
		m.uvs = append(m.uvs,
			math3d.Vec2{X: float32(t), Y: 0},
			math3d.Vec2{X: float32(t), Y: length},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-5 {
		n0 := mlomMul(ax, -1)
		cIdx := uint32(len(m.positions))
		m.positions = append(m.positions, a)
		m.normals = append(m.normals, n0)
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		ring := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			dir := mlomAdd(mlomMul(u, ca), mlomMul(v, sa))
			m.positions = append(m.positions, mlomAdd(a, mlomMul(dir, r0)))
			m.normals = append(m.normals, n0)
			m.uvs = append(m.uvs, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, cIdx, ring+uint32(next), ring+uint32(i))
		}
	}

	if cap1 && r1 > 1e-5 {
		cIdx := uint32(len(m.positions))
		m.positions = append(m.positions, b)
		m.normals = append(m.normals, ax)
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		ring := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			dir := mlomAdd(mlomMul(u, ca), mlomMul(v, sa))
			m.positions = append(m.positions, mlomAdd(b, mlomMul(dir, r1)))
			m.normals = append(m.normals, ax)
			m.uvs = append(m.uvs, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, cIdx, ring+uint32(i), ring+uint32(next))
		}
	}
}

func (m *mlomMesh) addTorus(center, axis math3d.Vec3, majorR, minorR float32, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	ax := mlomNorm(axis)
	u, v := mlomBasis(ax)

	base := uint32(len(m.positions))
	stride := minorSegs + 1
	for i := 0; i <= majorSegs; i++ {
		ti := float64(i) / float64(majorSegs)
		phi := ti * 2 * math.Pi
		cp, sp := float32(math.Cos(phi)), float32(math.Sin(phi))
		radial := mlomAdd(mlomMul(u, cp), mlomMul(v, sp))
		ringCenter := mlomAdd(center, mlomMul(radial, majorR))

		for j := 0; j <= minorSegs; j++ {
			tj := float64(j) / float64(minorSegs)
			theta := tj * 2 * math.Pi
			ct, st := float32(math.Cos(theta)), float32(math.Sin(theta))
			n := mlomAdd(mlomMul(radial, ct), mlomMul(ax, st))
			p := mlomAdd(ringCenter, mlomMul(n, minorR))
			m.positions = append(m.positions, p)
			m.normals = append(m.normals, mlomNorm(n))
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(ti), Y: float32(tj)})
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i*stride+j)
			b := base + uint32((i+1)*stride+j)
			c := base + uint32((i+1)*stride+j+1)
			d := base + uint32(i*stride+j+1)
			m.indices = append(m.indices, a, b, c, a, c, d)
		}
	}
}

func (m *mlomMesh) addGear(center, axis math3d.Vec3, outerR, innerR, width float32, teeth int) {
	ax := mlomNorm(axis)
	u, v := mlomBasis(ax)
	half := mlomMul(ax, width*0.5)
	m.addCylinder(mlomSub(center, half), mlomAdd(center, half), innerR, innerR, 18, true, true)
	if teeth < 6 {
		teeth = 6
	}
	toothThick := width * 0.88
	toothWidth := float32(2*math.Pi*float64(outerR)) / (float32(teeth) * 2.2)
	for i := 0; i < teeth; i++ {
		ang := float64(i) / float64(teeth) * 2 * math.Pi
		dir := mlomAdd(mlomMul(u, float32(math.Cos(ang))), mlomMul(v, float32(math.Sin(ang))))
		p0 := mlomAdd(center, mlomMul(dir, innerR*0.88))
		p1 := mlomAdd(center, mlomMul(dir, outerR))
		m.addOrientedBox(p0, p1, toothWidth, toothThick)
	}
}

func (m *mlomMesh) addBoatShuttle(center math3d.Vec3, length, width, height, yaw float32) {
	cy, sy := float32(math.Cos(float64(yaw))), float32(math.Sin(float64(yaw)))
	dir := math3d.Vec3{X: cy, Y: 0, Z: sy}
	// Tapered wooden boat shuttle constructed from center hull and pointed tips.
	midA := mlomSub(center, mlomMul(dir, length*0.26))
	midB := mlomAdd(center, mlomMul(dir, length*0.26))
	tipA := mlomSub(center, mlomMul(dir, length*0.50))
	tipB := mlomAdd(center, mlomMul(dir, length*0.50))
	m.addOrientedBox(midA, midB, width, height)
	m.addCylinder(midA, tipA, width*0.42, width*0.09, 8, true, true)
	m.addCylinder(midB, tipB, width*0.42, width*0.09, 8, true, true)
}

func (m *mlomMesh) addYarnSkein(center math3d.Vec3, length, radius, yaw, pitch float32) {
	cp, sp := float32(math.Cos(float64(pitch))), float32(math.Sin(float64(pitch)))
	cy, sy := float32(math.Cos(float64(yaw))), float32(math.Sin(float64(yaw)))
	dir := math3d.Vec3{X: cy * cp, Y: sp, Z: sy * cp}
	// Plump three-segment fusiform yarn skein.
	p0 := mlomSub(center, mlomMul(dir, length*0.50))
	p1 := mlomSub(center, mlomMul(dir, length*0.22))
	p2 := mlomAdd(center, mlomMul(dir, length*0.22))
	p3 := mlomAdd(center, mlomMul(dir, length*0.50))
	m.addCylinder(p0, p1, radius*0.42, radius, 10, true, false)
	m.addCylinder(p1, p2, radius, radius, 10, false, false)
	m.addCylinder(p2, p3, radius, radius*0.42, 10, false, true)
}

func (m *mlomMesh) addWickerBasket(cx, cy, cz, botR, topR, height float32, segs int) {
	if segs < 12 {
		segs = 12
	}
	base := math3d.Vec3{X: cx, Y: cy, Z: cz}
	top := math3d.Vec3{X: cx, Y: cy + height, Z: cz}
	// Solid tapered base + hollow-feeling stepped weave ribs + rolled wicker rim.
	m.addCylinder(base, top, botR, topR, segs, true, false)
	// Inner floor disk slightly recessed so overflowing skeins sit cleanly inside.
	m.addCylinder(
		math3d.Vec3{X: cx, Y: cy + height*0.55, Z: cz},
		math3d.Vec3{X: cx, Y: cy + height*0.60, Z: cz},
		botR+(topR-botR)*0.55-0.015,
		botR+(topR-botR)*0.60-0.015,
		segs, false, true,
	)
	// Horizontal woven ribs
	for i := 1; i <= 4; i++ {
		t := float32(i) / 5.0
		ry := cy + height*t
		rr := botR + (topR-botR)*t
		m.addTorus(math3d.Vec3{X: cx, Y: ry, Z: cz}, math3d.Vec3{Y: 1}, rr, 0.010, segs, 6)
	}
	// Thick rolled rim at the top.
	m.addTorus(top, math3d.Vec3{Y: 1}, topR, 0.020, segs, 8)
}

func mlomAddWeaverBench(p *mlomParts, cx, cz, width, depth, height float32) {
	seatThick := float32(0.045)
	seatY := height - seatThick*0.5
	// Plank seat top
	p.frame.addBox(cx, seatY, cz, width, seatThick, depth)
	// Trestle legs with slight splay
	legX := width*0.5 - 0.10
	legZ := depth*0.5 - 0.04
	for _, sx := range []float32{-1, 1} {
		lx := cx + sx*legX
		p.frame.addOrientedBox(
			math3d.Vec3{X: lx + sx*0.03, Y: 0, Z: cz - legZ},
			math3d.Vec3{X: lx, Y: seatY - seatThick*0.5, Z: cz - legZ*0.6},
			0.055, 0.042,
		)
		p.frame.addOrientedBox(
			math3d.Vec3{X: lx + sx*0.03, Y: 0, Z: cz + legZ},
			math3d.Vec3{X: lx, Y: seatY - seatThick*0.5, Z: cz + legZ*0.6},
			0.055, 0.042,
		)
		// Foot rail connecting front and back leg
		p.frame.addBox(lx+sx*0.025, 0.04, cz, 0.055, 0.045, depth*0.95)
	}
	// Central mortised stretcher
	p.frame.addBox(cx, height*0.36, cz, width-0.16, 0.055, 0.035)
}

func mlomAddBasketWithSkeins(p *mlomParts, cx, cz, scale float32, rng *mlomRNG, extraSkeins int) {
	botR := 0.16 * scale
	topR := 0.23 * scale
	h := 0.34 * scale
	p.prop.addWickerBasket(cx, 0, cz, botR, topR, h, 16)

	count := 5 + extraSkeins
	for i := 0; i < count; i++ {
		ang := float32(i)/float32(count)*2*math.Pi + rng.rangeF32(-0.25, 0.25)
		dist := rng.rangeF32(0.02, topR*0.65)
		sx := cx + float32(math.Cos(float64(ang)))*dist
		sz := cz + float32(math.Sin(float64(ang)))*dist
		sy := h*0.86 + rng.rangeF32(0.0, 0.09*scale)
		yaw := rng.rangeF32(0, 2*math.Pi)
		pitch := rng.rangeF32(-0.45, 0.45)
		if i%3 == 0 {
			p.cloth.addYarnSkein(math3d.Vec3{X: sx, Y: sy, Z: sz}, 0.24*scale, 0.046*scale, yaw, pitch)
		} else {
			p.yarn.addYarnSkein(math3d.Vec3{X: sx, Y: sy, Z: sz}, 0.23*scale, 0.044*scale, yaw, pitch)
		}
	}
}

// mlomBuildFloor constructs a classic medieval/colonial 4-shaft heavy oak timber floor treadle loom.
func mlomBuildFloor(p *mlomParts, bench bool, rng *mlomRNG) {
	halfW := float32(0.68)  // 1.36 m inner-to-outer width
	frontZ := float32(0.62) // Weaver sits at +Z
	backZ := float32(-0.62)
	postH := float32(1.48)
	postS := float32(0.085)

	// Four mortised corner posts with tenon finials
	for _, sx := range []float32{-1, 1} {
		x := sx * halfW
		p.frame.addBox(x, postH*0.5, frontZ, postS, postH, postS)
		p.frame.addBox(x, postH*0.5, backZ, postS, postH, postS)
		p.frame.addBox(x, postH+0.02, frontZ, postS*1.18, 0.04, postS*1.18)
		p.frame.addBox(x, postH+0.02, backZ, postS*1.18, 0.04, postS*1.18)

		// Lower and upper side stretchers
		p.frame.addBox(x, 0.14, 0, postS*0.85, 0.09, frontZ-backZ+postS)
		p.frame.addBox(x, 0.86, 0, postS*0.85, 0.085, frontZ-backZ+postS)
		p.frame.addBox(x, postH-0.06, 0, postS*0.85, 0.085, frontZ-backZ+postS)

		// Central castle upright post supporting heddle pulleys and beater pivot
		p.frame.addBox(x, 0.90, -0.04, postS*0.9, 1.56, postS*0.9)
		// Diagonal knee braces
		p.frame.addOrientedBox(
			math3d.Vec3{X: x, Y: 0.18, Z: frontZ - 0.04},
			math3d.Vec3{X: x, Y: 0.44, Z: frontZ - 0.28},
			0.05, 0.05,
		)
		p.frame.addOrientedBox(
			math3d.Vec3{X: x, Y: 0.18, Z: backZ + 0.04},
			math3d.Vec3{X: x, Y: 0.44, Z: backZ + 0.28},
			0.05, 0.05,
		)
	}

	// Crossbeams (rear base, front base, castle top bridge, back whip beam, front breast beam)
	beamSpan := halfW*2 + postS
	p.frame.addBox(0, 0.14, backZ, beamSpan, 0.09, postS*0.85)
	p.frame.addBox(0, 0.14, frontZ, beamSpan, 0.09, postS*0.85)
	p.frame.addBox(0, 1.66, -0.04, beamSpan+0.08, 0.09, 0.11)
	p.frame.addBox(0, 0.92, backZ, beamSpan, 0.075, 0.075)  // Back whip beam
	p.frame.addBox(0, 0.90, frontZ, beamSpan, 0.075, 0.095) // Front breast beam

	// Rear cylindrical warp beam wound with pale warp thread + right ratchet gear
	warpBeamY := float32(0.62)
	warpBeamZ := backZ + 0.08
	p.frame.addCylinder(
		math3d.Vec3{X: -halfW - 0.07, Y: warpBeamY, Z: warpBeamZ},
		math3d.Vec3{X: halfW + 0.09, Y: warpBeamY, Z: warpBeamZ},
		0.072, 0.072, 16, true, true,
	)
	p.warp.addCylinder(
		math3d.Vec3{X: -halfW + 0.11, Y: warpBeamY, Z: warpBeamZ},
		math3d.Vec3{X: halfW - 0.11, Y: warpBeamY, Z: warpBeamZ},
		0.112, 0.112, 18, true, true,
	)
	p.hardware.addGear(
		math3d.Vec3{X: halfW + 0.07, Y: warpBeamY, Z: warpBeamZ},
		math3d.Vec3{X: 1}, 0.135, 0.105, 0.032, 14,
	)

	// Lower front cloth beam wrapped with woven cloth + ratchet gear
	clothBeamY := float32(0.56)
	clothBeamZ := frontZ - 0.10
	p.frame.addCylinder(
		math3d.Vec3{X: -halfW - 0.07, Y: clothBeamY, Z: clothBeamZ},
		math3d.Vec3{X: halfW + 0.09, Y: clothBeamY, Z: clothBeamZ},
		0.058, 0.058, 16, true, true,
	)
	p.cloth.addCylinder(
		math3d.Vec3{X: -halfW + 0.11, Y: clothBeamY, Z: clothBeamZ},
		math3d.Vec3{X: halfW - 0.11, Y: clothBeamY, Z: clothBeamZ},
		0.088, 0.088, 18, true, true,
	)
	p.hardware.addGear(
		math3d.Vec3{X: halfW + 0.07, Y: clothBeamY, Z: clothBeamZ},
		math3d.Vec3{X: 1}, 0.115, 0.090, 0.028, 12,
	)

	// 4 suspended wooden heddle harnesses hanging from castle pulleys
	clothHalfW := halfW - 0.12
	for s := 0; s < 4; s++ {
		sz := float32(-0.18) + float32(s)*0.072
		lift := float32(0.0)
		if s%2 == 0 {
			lift = 0.065
		} else {
			lift = -0.055
		}
		topY := 1.15 + lift
		botY := 0.72 + lift

		// Harness frame rails
		p.frame.addBox(0, topY, sz, clothHalfW*2+0.06, 0.026, 0.018)
		p.frame.addBox(0, botY, sz, clothHalfW*2+0.06, 0.026, 0.018)
		p.frame.addBox(-clothHalfW-0.02, (topY+botY)*0.5, sz, 0.024, topY-botY, 0.018)
		p.frame.addBox(clothHalfW+0.02, (topY+botY)*0.5, sz, 0.024, topY-botY, 0.018)

		// Pulley rollers and suspension cords
		for _, sx := range []float32{-0.38, 0.38} {
			p.hardware.addCylinder(
				math3d.Vec3{X: sx, Y: 1.56, Z: sz - 0.012},
				math3d.Vec3{X: sx, Y: 1.56, Z: sz + 0.012},
				0.034, 0.034, 12, true, true,
			)
			p.warp.addOrientedBox(
				math3d.Vec3{X: sx, Y: topY + 0.01, Z: sz},
				math3d.Vec3{X: sx, Y: 1.56, Z: sz},
				0.008, 0.008,
			)
		}

		// Vertical heddle string cords inside harness
		for h := 0; h < 14; h++ {
			hx := -clothHalfW + 0.03 + float32(h)*(clothHalfW*2-0.06)/13.0
			p.warp.addOrientedBox(
				math3d.Vec3{X: hx, Y: botY + 0.01, Z: sz},
				math3d.Vec3{X: hx, Y: topY - 0.01, Z: sz},
				0.004, 0.004,
			)
		}
	}

	// Swinging overhead beater & reed assembly
	beaterZ := float32(0.16)
	for _, sx := range []float32{-1, 1} {
		x := sx * (clothHalfW + 0.06)
		p.frame.addOrientedBox(
			math3d.Vec3{X: x, Y: 1.62, Z: 0.06},
			math3d.Vec3{X: x, Y: 0.85, Z: beaterZ},
			0.038, 0.032,
		)
	}
	// Beater upper cap & lower shuttle race
	p.frame.addBox(0, 1.07, beaterZ, clothHalfW*2+0.16, 0.042, 0.045)
	p.frame.addBox(0, 0.86, beaterZ+0.02, clothHalfW*2+0.16, 0.048, 0.085)
	// Fine reed teeth
	reedCount := 24
	for i := 0; i < reedCount; i++ {
		rx := -clothHalfW + float32(i)*(clothHalfW*2)/float32(reedCount-1)
		p.hardware.addBox(rx, 0.965, beaterZ, 0.006, 0.18, 0.012)
	}

	// Taut warp threads from warp beam over back whip beam through shed to fell line
	fellZ := float32(0.26)
	threadCount := 22
	for i := 0; i < threadCount; i++ {
		tx := -clothHalfW + 0.02 + float32(i)*(clothHalfW*2-0.04)/float32(threadCount-1)
		jitter := rng.rangeF32(-0.003, 0.003)
		// Rear warp beam up to back whip beam
		p.warp.addOrientedBox(
			math3d.Vec3{X: tx, Y: warpBeamY + 0.09, Z: warpBeamZ},
			math3d.Vec3{X: tx, Y: 0.96, Z: backZ},
			0.007, 0.005,
		)
		// Split through upper and lower shed across harnesses to fell line
		shedY := float32(0.99)
		if i%2 == 1 {
			shedY = 0.89
		}
		p.warp.addOrientedBox(
			math3d.Vec3{X: tx, Y: 0.96, Z: backZ},
			math3d.Vec3{X: tx, Y: shedY + jitter, Z: -0.04},
			0.006, 0.005,
		)
		p.warp.addOrientedBox(
			math3d.Vec3{X: tx, Y: shedY + jitter, Z: -0.04},
			math3d.Vec3{X: tx, Y: 0.94, Z: fellZ},
			0.006, 0.005,
		)
	}

	// Woven colorful cloth strip advancing from fell line over front breast beam to cloth beam
	p.cloth.addBox(0, 0.942, (fellZ+frontZ)*0.5, clothHalfW*2, 0.014, frontZ-fellZ+0.03)
	// Decorative weft accent stripes across the woven cloth
	p.yarn.addBox(0, 0.946, fellZ+0.08, clothHalfW*2+0.004, 0.015, 0.032)
	p.yarn.addBox(0, 0.946, fellZ+0.21, clothHalfW*2+0.004, 0.015, 0.024)
	// Cloth descending over breast beam down to front cloth beam
	p.cloth.addOrientedBox(
		math3d.Vec3{X: 0, Y: 0.935, Z: frontZ + 0.025},
		math3d.Vec3{X: 0, Y: clothBeamY + 0.06, Z: clothBeamZ + 0.06},
		clothHalfW*2, 0.014,
	)

	// Wooden boat shuttle with wound yarn bobbin resting on the shuttle race
	shuttleX := rng.rangeF32(-0.18, 0.18)
	p.hardware.addBoatShuttle(math3d.Vec3{X: shuttleX, Y: 0.905, Z: beaterZ + 0.035}, 0.28, 0.052, 0.034, 0.08)
	p.yarn.addCylinder(
		math3d.Vec3{X: shuttleX - 0.045, Y: 0.916, Z: beaterZ + 0.035},
		math3d.Vec3{X: shuttleX + 0.045, Y: 0.916, Z: beaterZ + 0.035},
		0.014, 0.014, 10, true, true,
	)

	// 4 angled wooden foot treadles pivoted at rear lower crossbar with lamm tie-up cords
	for t := 0; t < 4; t++ {
		tx := -0.21 + float32(t)*0.14
		tipY := float32(0.18)
		if t == 1 {
			tipY = 0.08 // One treadle depressed to match open shed
		}
		p.hardware.addOrientedBox(
			math3d.Vec3{X: tx, Y: 0.14, Z: backZ + 0.06},
			math3d.Vec3{X: tx, Y: tipY, Z: frontZ - 0.10},
			0.058, 0.028,
		)
		// Tie-up cord from treadle to harness
		p.warp.addOrientedBox(
			math3d.Vec3{X: tx, Y: tipY + 0.03, Z: -0.06},
			math3d.Vec3{X: tx, Y: 0.72, Z: -0.18 + float32(t)*0.072},
			0.007, 0.007,
		)
	}

	if bench {
		mlomAddWeaverBench(p, 0, frontZ+0.42, 1.08, 0.30, 0.56)
		mlomAddBasketWithSkeins(p, halfW+0.36, 0.18, 1.0, rng, 1)
	}
}

// mlomBuildTapestry constructs a tall upright royal/medieval guild vertical tapestry frame loom.
func mlomBuildTapestry(p *mlomParts, bench bool, rng *mlomRNG) {
	halfW := float32(0.66)
	height := float32(2.12)
	postS := float32(0.095)

	// Two tall uprights on heavy splayed trestle feet with angled buttresses
	for _, sx := range []float32{-1, 1} {
		x := sx * halfW
		// Foot beam running along Z
		p.frame.addBox(x, 0.055, 0, 0.12, 0.11, 0.82)
		// Main vertical upright
		p.frame.addBox(x, height*0.5, 0, postS, height, postS)
		// Carved finial cap
		p.frame.addBox(x, height+0.035, 0, postS*1.28, 0.07, postS*1.28)
		// Front and rear stabilizing struts
		p.frame.addOrientedBox(
			math3d.Vec3{X: x, Y: 0.08, Z: 0.34},
			math3d.Vec3{X: x, Y: 0.52, Z: 0.02},
			0.065, 0.055,
		)
		p.frame.addOrientedBox(
			math3d.Vec3{X: x, Y: 0.08, Z: -0.34},
			math3d.Vec3{X: x, Y: 0.52, Z: -0.02},
			0.065, 0.055,
		)
	}

	// Crown header beam and lower shelf crossbar
	p.frame.addBox(0, height-0.06, 0, halfW*2+0.24, 0.10, 0.11)
	p.frame.addBox(0, 0.22, 0, halfW*2+0.08, 0.08, 0.08)

	// Upper warp roller beam and lower tapestry cloth roller beam
	topBeamY := float32(1.88)
	botBeamY := float32(0.46)
	p.frame.addCylinder(
		math3d.Vec3{X: -halfW - 0.10, Y: topBeamY, Z: 0},
		math3d.Vec3{X: halfW + 0.10, Y: topBeamY, Z: 0},
		0.062, 0.062, 16, true, true,
	)
	p.frame.addCylinder(
		math3d.Vec3{X: -halfW - 0.10, Y: botBeamY, Z: 0},
		math3d.Vec3{X: halfW + 0.10, Y: botBeamY, Z: 0},
		0.068, 0.068, 16, true, true,
	)

	// Rolled tapestry on bottom beam & wound warp on top beam
	tapHalfW := halfW - 0.11
	p.warp.addCylinder(
		math3d.Vec3{X: -tapHalfW, Y: topBeamY, Z: 0},
		math3d.Vec3{X: tapHalfW, Y: topBeamY, Z: 0},
		0.085, 0.085, 16, true, true,
	)
	p.cloth.addCylinder(
		math3d.Vec3{X: -tapHalfW, Y: botBeamY, Z: 0},
		math3d.Vec3{X: tapHalfW, Y: botBeamY, Z: 0},
		0.095, 0.095, 16, true, true,
	)

	// Spoked tensioning capstan wheels on the right upright
	for _, cy := range []float32{topBeamY, botBeamY} {
		wx := halfW + 0.11
		p.hardware.addTorus(math3d.Vec3{X: wx, Y: cy, Z: 0}, math3d.Vec3{X: 1}, 0.14, 0.018, 16, 8)
		for sp := 0; sp < 4; sp++ {
			ang := float64(sp) * math.Pi / 2.0
			dy := float32(math.Sin(ang)) * 0.17
			dz := float32(math.Cos(ang)) * 0.17
			p.hardware.addCylinder(
				math3d.Vec3{X: wx, Y: cy - dy, Z: -dz},
				math3d.Vec3{X: wx, Y: cy + dy, Z: dz},
				0.012, 0.012, 8, true, true,
			)
		}
	}

	// Projecting heddle rod brackets and shed bar
	for _, sx := range []float32{-1, 1} {
		p.frame.addBox(sx*halfW, 1.50, 0.11, 0.05, 0.05, 0.22)
	}
	p.frame.addCylinder(
		math3d.Vec3{X: -halfW - 0.04, Y: 1.50, Z: 0.19},
		math3d.Vec3{X: halfW + 0.04, Y: 1.50, Z: 0.19},
		0.022, 0.022, 12, true, true,
	)

	// Full vertical curtain of taut pale warp threads
	threadCount := 28
	for i := 0; i < threadCount; i++ {
		tx := -tapHalfW + 0.015 + float32(i)*(tapHalfW*2-0.03)/float32(threadCount-1)
		zOff := float32(0.014)
		if i%2 == 1 {
			zOff = -0.014
		}
		p.warp.addOrientedBox(
			math3d.Vec3{X: tx, Y: botBeamY, Z: zOff},
			math3d.Vec3{X: tx, Y: topBeamY, Z: zOff},
			0.0055, 0.0055,
		)
	}

	// Partially woven rich heraldic tapestry panel rising ~58% up the warp
	tapBotY := botBeamY + 0.06
	tapTopY := float32(1.30)
	tapH := tapTopY - tapBotY
	p.cloth.addBox(0, (tapBotY+tapTopY)*0.5, 0, tapHalfW*2, tapH, 0.022)
	// Stepped weaving work-edge along the top of the tapestry
	for i := 0; i < 5; i++ {
		sx := -tapHalfW + 0.11 + float32(i)*(tapHalfW*2-0.22)/4.0
		sh := 0.05 + rng.rangeF32(0.01, 0.08)
		p.cloth.addBox(sx, tapTopY+sh*0.5, 0, 0.16, sh, 0.022)
	}

	// Burnished gold heraldic tapestry border & central diamond/chevron emblem
	borderW := float32(0.042)
	p.hardware.addBox(-tapHalfW+borderW*0.5, (tapBotY+tapTopY)*0.5, 0, borderW, tapH, 0.027)
	p.hardware.addBox(tapHalfW-borderW*0.5, (tapBotY+tapTopY)*0.5, 0, borderW, tapH, 0.027)
	p.hardware.addBox(0, tapBotY+borderW*0.5, 0, tapHalfW*2, borderW, 0.027)
	// Central heraldic diamond motif on both faces
	midY := (tapBotY + tapTopY) * 0.5
	for _, dz := range []float32{-0.014, 0.014} {
		p.hardware.addOrientedBox(math3d.Vec3{X: 0, Y: midY + 0.24, Z: dz}, math3d.Vec3{X: 0.20, Y: midY, Z: dz}, 0.036, 0.010)
		p.hardware.addOrientedBox(math3d.Vec3{X: 0.20, Y: midY, Z: dz}, math3d.Vec3{X: 0, Y: midY - 0.24, Z: dz}, 0.036, 0.010)
		p.hardware.addOrientedBox(math3d.Vec3{X: 0, Y: midY - 0.24, Z: dz}, math3d.Vec3{X: -0.20, Y: midY, Z: dz}, 0.036, 0.010)
		p.hardware.addOrientedBox(math3d.Vec3{X: -0.20, Y: midY, Z: dz}, math3d.Vec3{X: 0, Y: midY + 0.24, Z: dz}, 0.036, 0.010)
	}
	// Accent woven stripe & bobbin pins tucked along the tapestry
	p.yarn.addBox(0, tapBotY+0.12, 0, tapHalfW*2-0.08, 0.045, 0.026)
	for b := 0; b < 3; b++ {
		bx := -0.28 + float32(b)*0.28
		p.yarn.addCylinder(
			math3d.Vec3{X: bx, Y: tapTopY - 0.02, Z: 0.045},
			math3d.Vec3{X: bx, Y: tapTopY - 0.14, Z: 0.045},
			0.016, 0.014, 10, true, true,
		)
	}

	if bench {
		mlomAddWeaverBench(p, 0, 0.56, 0.92, 0.28, 0.58)
		mlomAddBasketWithSkeins(p, halfW+0.34, 0.16, 0.95, rng, 1)
	}
}

// mlomBuildViking constructs an ancient Norse slanted A-frame warp-weighted loom.
func mlomBuildViking(p *mlomParts, bench bool, rng *mlomRNG) {
	halfW := float32(0.58)
	height := float32(1.92)
	leanZ := float32(-0.46) // Leaning back ~13.5 degrees

	// Two slanted tapered wooden uprights with forked top cradles and rear prop struts
	for _, sx := range []float32{-1, 1} {
		x := sx * halfW
		bot := math3d.Vec3{X: x, Y: 0, Z: 0.22}
		top := math3d.Vec3{X: x, Y: height, Z: 0.22 + leanZ}
		p.frame.addCylinder(bot, top, 0.052, 0.040, 10, true, true)

		// Rear stabilizing A-frame leg so the loom stands freely on y=0
		rearFoot := math3d.Vec3{X: x, Y: 0, Z: -0.52}
		rearJoin := math3d.Vec3{X: x, Y: height * 0.72, Z: 0.22 + leanZ*0.72}
		p.frame.addCylinder(rearFoot, rearJoin, 0.040, 0.032, 10, true, true)
		// Side tie-brace
		p.frame.addOrientedBox(
			math3d.Vec3{X: x, Y: 0.42, Z: 0.22 + leanZ*0.22},
			math3d.Vec3{X: x, Y: 0.42, Z: -0.40},
			0.038, 0.032,
		)
		// Projecting forked bracket for heddle rod
		p.frame.addOrientedBox(
			math3d.Vec3{X: x, Y: 1.06, Z: 0.22 + leanZ*0.55},
			math3d.Vec3{X: x, Y: 1.12, Z: 0.22 + leanZ*0.55 + 0.24},
			0.036, 0.036,
		)
	}

	// Thick horizontal top cloth beam resting across the uprights
	topZ := 0.22 + leanZ
	topY := height - 0.08
	p.frame.addCylinder(
		math3d.Vec3{X: -halfW - 0.12, Y: topY, Z: topZ},
		math3d.Vec3{X: halfW + 0.12, Y: topY, Z: topZ},
		0.058, 0.058, 14, true, true,
	)

	// Lower shed bar & projecting heddle rod
	shedY := float32(0.56)
	shedZ := 0.22 + leanZ*(shedY/height) + 0.04
	p.frame.addCylinder(
		math3d.Vec3{X: -halfW - 0.04, Y: shedY, Z: shedZ},
		math3d.Vec3{X: halfW + 0.04, Y: shedY, Z: shedZ},
		0.030, 0.030, 12, true, true,
	)
	p.hardware.addCylinder(
		math3d.Vec3{X: -halfW - 0.08, Y: 1.12, Z: 0.22 + leanZ*0.55 + 0.20},
		math3d.Vec3{X: halfW + 0.08, Y: 1.12, Z: 0.22 + leanZ*0.55 + 0.20},
		0.022, 0.022, 12, true, true,
	)

	// Rolled Norse wool cloth on top beam + partially woven hanging panel
	clothHalfW := halfW - 0.10
	p.cloth.addCylinder(
		math3d.Vec3{X: -clothHalfW, Y: topY, Z: topZ},
		math3d.Vec3{X: clothHalfW, Y: topY, Z: topZ},
		0.084, 0.084, 16, true, true,
	)
	fellY := float32(1.22)
	fellZ := topZ + 0.10
	p.cloth.addOrientedBox(
		math3d.Vec3{X: 0, Y: topY - 0.02, Z: topZ + 0.06},
		math3d.Vec3{X: 0, Y: fellY, Z: fellZ},
		clothHalfW*2, 0.018,
	)
	// Decorative Norse tablet-woven starting border
	p.yarn.addOrientedBox(
		math3d.Vec3{X: 0, Y: topY - 0.08, Z: topZ + 0.068},
		math3d.Vec3{X: 0, Y: topY - 0.17, Z: topZ + 0.078},
		clothHalfW*2+0.006, 0.022,
	)

	// Vertical bundles of warp threads hanging from fell line to fired clay loom weights
	weightsPerRow := 9
	for row := 0; row < 2; row++ {
		zBase := fellZ + 0.05
		if row == 1 {
			zBase = shedZ - 0.05
		}
		for i := 0; i < weightsPerRow; i++ {
			wx := -clothHalfW + 0.04 + float32(i)*(clothHalfW*2-0.08)/float32(weightsPerRow-1)
			wy := float32(0.24) + float32(row)*0.07 + rng.rangeF32(-0.035, 0.035)
			// Warp thread bundle from fell line to clay weight
			p.warp.addOrientedBox(
				math3d.Vec3{X: wx, Y: fellY, Z: fellZ},
				math3d.Vec3{X: wx, Y: wy + 0.03, Z: zBase},
				0.010, 0.010,
			)
			// Hanging fired terracotta clay donut loom weight
			tilt := rng.rangeF32(-0.22, 0.22)
			p.prop.addTorus(
				math3d.Vec3{X: wx, Y: wy, Z: zBase},
				math3d.Vec3{X: tilt, Y: 0.12, Z: 1},
				0.036, 0.019, 12, 8,
			)
		}
	}

	// Wooden Viking weaving sword beater leaning against the right upright
	p.hardware.addOrientedBox(
		math3d.Vec3{X: halfW + 0.14, Y: 0.02, Z: 0.24},
		math3d.Vec3{X: halfW + 0.05, Y: 0.78, Z: 0.08},
		0.052, 0.014,
	)

	if bench {
		mlomAddWeaverBench(p, 0, 0.62, 0.84, 0.26, 0.44)
		mlomAddBasketWithSkeins(p, -halfW-0.32, 0.08, 0.88, rng, 0)
	}
}

// mlomBuildIndustrial constructs a Victorian textile-mill cast-iron mechanized power loom with Jacquard tower.
func mlomBuildIndustrial(p *mlomParts, bench bool, rng *mlomRNG) {
	halfW := float32(0.76)
	frontZ := float32(0.56)
	backZ := float32(-0.56)
	bodyH := float32(1.36)

	// Heavy cast-iron side cheeks with bolted flanged feet and arched cross-braces
	for _, sx := range []float32{-1, 1} {
		x := sx * halfW
		// Flanged base runner
		p.frame.addBox(x, 0.04, 0, 0.14, 0.08, frontZ-backZ+0.20)
		// Front and rear heavy ribbed columns
		p.frame.addBox(x, bodyH*0.5, frontZ, 0.09, bodyH, 0.10)
		p.frame.addBox(x, bodyH*0.5, backZ, 0.09, bodyH, 0.10)
		// Top side beam and lower tie girder
		p.frame.addBox(x, bodyH-0.06, 0, 0.08, 0.10, frontZ-backZ+0.06)
		p.frame.addBox(x, 0.48, 0, 0.07, 0.08, frontZ-backZ)
		// Diagonal cast-iron truss X-brace
		p.frame.addOrientedBox(
			math3d.Vec3{X: x, Y: 0.10, Z: backZ + 0.05},
			math3d.Vec3{X: x, Y: bodyH - 0.12, Z: frontZ - 0.05},
			0.05, 0.04,
		)
		p.frame.addOrientedBox(
			math3d.Vec3{X: x, Y: 0.10, Z: frontZ - 0.05},
			math3d.Vec3{X: x, Y: bodyH - 0.12, Z: backZ + 0.05},
			0.05, 0.04,
		)
		// Overhead gantry pillars rising to Jacquard tower
		p.frame.addBox(x*0.72, 1.78, -0.04, 0.075, 0.90, 0.085)
	}

	// Main cross girders and gantry bridge
	p.frame.addBox(0, 0.18, 0, halfW*2, 0.08, 0.10)
	p.frame.addBox(0, 0.92, frontZ, halfW*2+0.12, 0.085, 0.11) // Breast beam
	p.frame.addBox(0, 0.96, backZ, halfW*2+0.12, 0.08, 0.09)   // Back rail
	p.frame.addBox(0, 2.20, -0.04, halfW*1.55, 0.09, 0.14)     // Jacquard gantry bridge

	// Overhead Jacquard punch-card head box & rotating card prism
	p.frame.addBox(0, 2.04, -0.04, 0.56, 0.30, 0.34)
	p.hardware.addBox(0.36, 2.04, -0.04, 0.14, 0.14, 0.30) // Square Jacquard prism
	// Cascading chain of linked rectangular punch cards draping down the right side
	for c := 0; c < 9; c++ {
		t := float32(c) / 8.0
		cx := 0.44 + float32(math.Sin(float64(t)*math.Pi))*0.10
		cy := 1.98 - t*0.86
		p.prop.addBox(cx, cy, -0.04, 0.016, 0.082, 0.25)
	}

	// Harness cord fan descending from Jacquard head to the warp shed
	clothHalfW := halfW - 0.14
	for i := 0; i < 16; i++ {
		hx := -clothHalfW + 0.04 + float32(i)*(clothHalfW*2-0.08)/15.0
		p.warp.addOrientedBox(
			math3d.Vec3{X: hx * 0.35, Y: 1.88, Z: -0.04},
			math3d.Vec3{X: hx, Y: 0.96, Z: -0.04},
			0.005, 0.005,
		)
	}

	// Rear warp beam, front cloth roller, taut warp sheet, and wide advancing bolt of cloth
	p.frame.addCylinder(
		math3d.Vec3{X: -halfW - 0.06, Y: 0.64, Z: backZ + 0.06},
		math3d.Vec3{X: halfW + 0.06, Y: 0.64, Z: backZ + 0.06},
		0.075, 0.075, 16, true, true,
	)
	p.warp.addCylinder(
		math3d.Vec3{X: -clothHalfW, Y: 0.64, Z: backZ + 0.06},
		math3d.Vec3{X: clothHalfW, Y: 0.64, Z: backZ + 0.06},
		0.135, 0.135, 18, true, true,
	)
	p.cloth.addCylinder(
		math3d.Vec3{X: -clothHalfW, Y: 0.58, Z: frontZ - 0.08},
		math3d.Vec3{X: clothHalfW, Y: 0.58, Z: frontZ - 0.08},
		0.115, 0.115, 18, true, true,
	)

	// Mechanical batten, reed, and dual shuttle boxes
	p.hardware.addBox(0, 1.00, 0.14, clothHalfW*2+0.10, 0.16, 0.04)
	p.frame.addBox(-halfW+0.02, 0.96, 0.16, 0.22, 0.11, 0.12)
	p.frame.addBox(halfW-0.02, 0.96, 0.16, 0.22, 0.11, 0.12)

	// Warp sheet and advancing woven cloth bolt
	for i := 0; i < 20; i++ {
		tx := -clothHalfW + float32(i)*(clothHalfW*2)/19.0
		p.warp.addOrientedBox(
			math3d.Vec3{X: tx, Y: 0.96, Z: backZ},
			math3d.Vec3{X: tx, Y: 0.95, Z: 0.20},
			0.007, 0.005,
		)
	}
	p.cloth.addBox(0, 0.955, 0.39, clothHalfW*2, 0.015, 0.38)
	p.yarn.addBox(0, 0.960, 0.34, clothHalfW*2+0.004, 0.016, 0.045)
	p.cloth.addOrientedBox(
		math3d.Vec3{X: 0, Y: 0.945, Z: frontZ + 0.02},
		math3d.Vec3{X: 0, Y: 0.62, Z: frontZ - 0.01},
		clothHalfW*2, 0.015,
	)

	// Right-side spoked flywheel, drive pulley, and overhead leather drive belt
	flyX := halfW + 0.12
	flyY := float32(0.76)
	p.hardware.addTorus(math3d.Vec3{X: flyX, Y: flyY, Z: 0.08}, math3d.Vec3{X: 1}, 0.28, 0.032, 20, 8)
	p.hardware.addCylinder(
		math3d.Vec3{X: halfW, Y: flyY, Z: 0.08},
		math3d.Vec3{X: flyX + 0.06, Y: flyY, Z: 0.08},
		0.055, 0.055, 14, true, true,
	)
	for sp := 0; sp < 6; sp++ {
		ang := float64(sp) * math.Pi / 3.0
		dy := float32(math.Sin(ang)) * 0.27
		dz := float32(math.Cos(ang)) * 0.27
		p.hardware.addCylinder(
			math3d.Vec3{X: flyX, Y: flyY, Z: 0.08},
			math3d.Vec3{X: flyX, Y: flyY + dy, Z: 0.08 + dz},
			0.015, 0.015, 8, true, true,
		)
	}
	// Stepped belt pulley + flat leather drive belt rising to upper idler
	pulleyX := flyX + 0.09
	p.hardware.addCylinder(
		math3d.Vec3{X: pulleyX - 0.04, Y: flyY, Z: 0.08},
		math3d.Vec3{X: pulleyX + 0.04, Y: flyY, Z: 0.08},
		0.14, 0.14, 16, true, true,
	)
	p.prop.addOrientedBox(
		math3d.Vec3{X: pulleyX, Y: flyY, Z: 0.21},
		math3d.Vec3{X: pulleyX, Y: 2.08, Z: 0.14},
		0.065, 0.012,
	)
	p.prop.addOrientedBox(
		math3d.Vec3{X: pulleyX, Y: flyY, Z: -0.05},
		math3d.Vec3{X: pulleyX, Y: 2.08, Z: -0.02},
		0.065, 0.012,
	)

	// Left-side meshed cast-iron spur gear train
	gearX := -halfW - 0.09
	p.hardware.addGear(math3d.Vec3{X: gearX, Y: 0.76, Z: 0.08}, math3d.Vec3{X: 1}, 0.22, 0.18, 0.042, 18)
	p.hardware.addGear(math3d.Vec3{X: gearX, Y: 0.64, Z: -0.24}, math3d.Vec3{X: 1}, 0.14, 0.11, 0.042, 12)
	p.hardware.addGear(math3d.Vec3{X: gearX, Y: 0.58, Z: 0.36}, math3d.Vec3{X: 1}, 0.13, 0.10, 0.042, 12)

	if bench {
		mlomAddWeaverBench(p, 0, frontZ+0.44, 0.72, 0.28, 0.54)
		mlomAddBasketWithSkeins(p, -halfW-0.38, 0.18, 0.92, rng, 1)
	}
}

// mlomBuildTabletop constructs a compact artisan wooden rigid-heddle tabletop weaving loom with yarn skeins.
func mlomBuildTabletop(p *mlomParts, bench bool, rng *mlomRNG) {
	halfW := float32(0.32)
	frontZ := float32(0.28)
	backZ := float32(-0.28)
	railY := float32(0.065)

	// Finely joined low-profile side rails & center heddle support blocks
	for _, sx := range []float32{-1, 1} {
		x := sx * halfW
		p.frame.addBox(x, railY, 0, 0.036, 0.13, frontZ-backZ+0.06)
		// Notched upright heddle blocks
		p.frame.addBox(x, 0.17, -0.02, 0.042, 0.14, 0.095)
	}
	// Front and rear apron crossbars + cylindrical rollers with ratchet pawls
	p.frame.addBox(0, 0.032, frontZ-0.02, halfW*2, 0.034, 0.04)
	p.frame.addBox(0, 0.032, backZ+0.02, halfW*2, 0.034, 0.04)

	for _, bz := range []float32{backZ, frontZ} {
		p.frame.addCylinder(
			math3d.Vec3{X: -halfW - 0.03, Y: 0.095, Z: bz},
			math3d.Vec3{X: halfW + 0.04, Y: 0.095, Z: bz},
			0.024, 0.024, 14, true, true,
		)
		p.hardware.addGear(
			math3d.Vec3{X: halfW + 0.032, Y: 0.095, Z: bz},
			math3d.Vec3{X: 1}, 0.048, 0.036, 0.014, 12,
		)
	}

	// Rigid-heddle frame seated in the side blocks
	clothHalfW := halfW - 0.05
	p.hardware.addBox(0, 0.255, -0.02, clothHalfW*2+0.08, 0.020, 0.016)
	p.hardware.addBox(0, 0.115, -0.02, clothHalfW*2+0.08, 0.020, 0.016)
	for i := 0; i < 18; i++ {
		hx := -clothHalfW + float32(i)*(clothHalfW*2)/17.0
		p.hardware.addBox(hx, 0.185, -0.02, 0.005, 0.13, 0.008)
	}

	// Wound warp on rear roller, taut warp threads, and colorful woven cloth advancing to front roller
	p.warp.addCylinder(
		math3d.Vec3{X: -clothHalfW, Y: 0.095, Z: backZ},
		math3d.Vec3{X: clothHalfW, Y: 0.095, Z: backZ},
		0.038, 0.038, 14, true, true,
	)
	for i := 0; i < 16; i++ {
		tx := -clothHalfW + float32(i)*(clothHalfW*2)/15.0
		p.warp.addOrientedBox(
			math3d.Vec3{X: tx, Y: 0.128, Z: backZ},
			math3d.Vec3{X: tx, Y: 0.155, Z: 0.06},
			0.004, 0.003,
		)
	}
	p.cloth.addBox(0, 0.138, 0.165, clothHalfW*2, 0.010, 0.22)
	p.yarn.addBox(0, 0.141, 0.14, clothHalfW*2+0.003, 0.011, 0.024)
	p.cloth.addCylinder(
		math3d.Vec3{X: -clothHalfW, Y: 0.095, Z: frontZ},
		math3d.Vec3{X: clothHalfW, Y: 0.095, Z: frontZ},
		0.035, 0.035, 14, true, true,
	)

	// Flat wooden stick shuttle wound with yarn resting diagonally across the warp
	p.hardware.addBoatShuttle(math3d.Vec3{X: 0.02, Y: 0.156, Z: 0.07}, 0.36, 0.032, 0.012, 0.14)
	p.yarn.addCylinder(
		math3d.Vec3{X: -0.08, Y: 0.158, Z: 0.056},
		math3d.Vec3{X: 0.12, Y: 0.158, Z: 0.084},
		0.012, 0.012, 10, true, true,
	)

	// Plump loose wool skeins resting on the tabletop beside the loom
	p.yarn.addYarnSkein(math3d.Vec3{X: halfW + 0.12, Y: 0.036, Z: 0.06}, 0.22, 0.036, rng.rangeF32(-0.3, 0.3), 0)
	p.cloth.addYarnSkein(math3d.Vec3{X: halfW + 0.16, Y: 0.034, Z: -0.06}, 0.20, 0.034, rng.rangeF32(0.4, 0.9), 0)

	if bench {
		// Compact tabletop wicker yarn basket with extra skeins on the left side
		mlomAddBasketWithSkeins(p, -halfW-0.18, 0.02, 0.52, rng, 0)
	}
}

// mlomBuildWorkshop constructs a full medieval tailor/weaver workshop set: floor loom flanked by
// an overflowing wicker yarn basket, secondary dye basket, and wooden yarn spool rack.
func mlomBuildWorkshop(p *mlomParts, bench bool, rng *mlomRNG) {
	// Start with the floor loom without its default single basket so we can place the full workshop spread.
	mlomBuildFloor(p, false, rng)

	if bench {
		mlomAddWeaverBench(p, 0, 1.04, 1.12, 0.32, 0.56)
	}

	// Large overflowing woven wicker yarn basket on the right side
	mlomAddBasketWithSkeins(p, 1.08, 0.18, 1.18, rng, 5)
	// Extra tumbled skeins spilled near the basket base
	p.yarn.addYarnSkein(math3d.Vec3{X: 1.32, Y: 0.044, Z: 0.40}, 0.24, 0.044, rng.rangeF32(0.2, 0.8), 0)
	p.cloth.addYarnSkein(math3d.Vec3{X: 1.24, Y: 0.042, Z: 0.50}, 0.22, 0.042, rng.rangeF32(-0.6, -0.1), 0)

	// Secondary smaller wicker basket on the left side
	mlomAddBasketWithSkeins(p, -1.04, 0.30, 0.82, rng, 1)

	// Wooden bobbin / yarn spool rack on the left rear
	rx := float32(-1.08)
	rz := float32(-0.32)
	p.frame.addBox(rx, 0.03, rz, 0.44, 0.06, 0.32)
	p.frame.addBox(rx-0.17, 0.46, rz, 0.045, 0.86, 0.045)
	p.frame.addBox(rx+0.17, 0.46, rz, 0.045, 0.86, 0.045)
	p.frame.addBox(rx, 0.88, rz, 0.44, 0.05, 0.05)
	for tier := 0; tier < 3; tier++ {
		ty := 0.28 + float32(tier)*0.24
		p.hardware.addCylinder(
			math3d.Vec3{X: rx - 0.18, Y: ty, Z: rz},
			math3d.Vec3{X: rx + 0.18, Y: ty, Z: rz},
			0.010, 0.010, 8, true, true,
		)
		for sp := 0; sp < 3; sp++ {
			sx := rx - 0.10 + float32(sp)*0.10
			target := &p.yarn
			if (tier+sp)%2 == 0 {
				target = &p.cloth
			}
			target.addCylinder(
				math3d.Vec3{X: sx - 0.034, Y: ty, Z: rz},
				math3d.Vec3{X: sx + 0.034, Y: ty, Z: rz},
				0.036, 0.036, 12, true, true,
			)
		}
	}
}

func mlomFrameMaterial(finish string) scenemodel.Material {
	switch finish {
	case "walnut":
		return scenemodel.Material{
			Name:      "loom_frame_walnut",
			BaseColor: math3d.Vec4{X: 0.25, Y: 0.16, Z: 0.10, W: 1},
			Roughness: 0.62,
			Metallic:  0.02,
			AlphaMode: render3d.AlphaOpaque,
		}
	case "weathered":
		return scenemodel.Material{
			Name:      "loom_frame_weathered",
			BaseColor: math3d.Vec4{X: 0.42, Y: 0.39, Z: 0.35, W: 1},
			Roughness: 0.86,
			Metallic:  0.01,
			AlphaMode: render3d.AlphaOpaque,
		}
	case "iron":
		return scenemodel.Material{
			Name:      "loom_frame_iron",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1},
			Roughness: 0.48,
			Metallic:  0.82,
			AlphaMode: render3d.AlphaOpaque,
		}
	default: // oak
		return scenemodel.Material{
			Name:      "loom_frame_oak",
			BaseColor: math3d.Vec4{X: 0.46, Y: 0.31, Z: 0.17, W: 1},
			Roughness: 0.72,
			Metallic:  0.02,
			AlphaMode: render3d.AlphaOpaque,
		}
	}
}

func mlomClothAndYarnColors(clothColor string) (math3d.Vec4, math3d.Vec4) {
	switch clothColor {
	case "indigo":
		return math3d.Vec4{X: 0.14, Y: 0.20, Z: 0.44, W: 1}, math3d.Vec4{X: 0.78, Y: 0.58, Z: 0.20, W: 1}
	case "emerald":
		return math3d.Vec4{X: 0.11, Y: 0.38, Z: 0.22, W: 1}, math3d.Vec4{X: 0.80, Y: 0.62, Z: 0.22, W: 1}
	case "ochre":
		return math3d.Vec4{X: 0.72, Y: 0.50, Z: 0.14, W: 1}, math3d.Vec4{X: 0.54, Y: 0.14, Z: 0.16, W: 1}
	case "linen":
		return math3d.Vec4{X: 0.80, Y: 0.75, Z: 0.64, W: 1}, math3d.Vec4{X: 0.22, Y: 0.28, Z: 0.52, W: 1}
	default: // crimson
		return math3d.Vec4{X: 0.58, Y: 0.11, Z: 0.13, W: 1}, math3d.Vec4{X: 0.82, Y: 0.64, Z: 0.20, W: 1}
	}
}

func mlomHardwareMaterial(preset string) scenemodel.Material {
	switch preset {
	case "industrial":
		return scenemodel.Material{
			Name:      "loom_hardware_iron",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.36, Z: 0.39, W: 1},
			Roughness: 0.38,
			Metallic:  0.85,
			AlphaMode: render3d.AlphaOpaque,
		}
	case "tapestry":
		return scenemodel.Material{
			Name:      "loom_gold_trim",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.60, Z: 0.18, W: 1},
			Roughness: 0.42,
			Metallic:  0.55,
			AlphaMode: render3d.AlphaOpaque,
		}
	default:
		return scenemodel.Material{
			Name:      "loom_shuttle_wood",
			BaseColor: math3d.Vec4{X: 0.60, Y: 0.43, Z: 0.24, W: 1},
			Roughness: 0.52,
			Metallic:  0.04,
			AlphaMode: render3d.AlphaOpaque,
		}
	}
}

func mlomPropMaterial(preset string) scenemodel.Material {
	switch preset {
	case "viking":
		return scenemodel.Material{
			Name:        "loom_clay_weights",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.60, Y: 0.34, Z: 0.22, W: 1},
			Roughness:   0.86,
			Metallic:    0.00,
			AlphaMode:   render3d.AlphaOpaque,
		}
	case "industrial":
		return scenemodel.Material{
			Name:        "loom_belt_cards",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.42, Y: 0.28, Z: 0.16, W: 1},
			Roughness:   0.74,
			Metallic:    0.04,
			AlphaMode:   render3d.AlphaOpaque,
		}
	default:
		return scenemodel.Material{
			Name:        "loom_wicker_basket",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.64, Y: 0.49, Z: 0.28, W: 1},
			Roughness:   0.82,
			Metallic:    0.00,
			AlphaMode:   render3d.AlphaOpaque,
		}
	}
}

func mlomCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mlomCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mlomCleanFloat(v[0]), mlomCleanFloat(v[1]), mlomCleanFloat(v[2])}
}

func mlomBuild(opts mlomOptions) (*scenemodel.Built, mlomReport, error) {
	rng := mlomNewRNG(opts.Seed)
	var parts mlomParts

	switch opts.Preset {
	case "floor":
		mlomBuildFloor(&parts, opts.Bench, rng)
	case "tapestry":
		mlomBuildTapestry(&parts, opts.Bench, rng)
	case "viking":
		mlomBuildViking(&parts, opts.Bench, rng)
	case "industrial":
		mlomBuildIndustrial(&parts, opts.Bench, rng)
	case "tabletop":
		mlomBuildTabletop(&parts, opts.Bench, rng)
	case "workshop":
		mlomBuildWorkshop(&parts, opts.Bench, rng)
	default:
		return nil, mlomReport{}, fmt.Errorf("gen mesh loom: unknown style %q", opts.Preset)
	}

	meshes := []*mlomMesh{
		&parts.frame,
		&parts.warp,
		&parts.cloth,
		&parts.hardware,
		&parts.prop,
		&parts.yarn,
	}

	// Ground cleanly on y = 0, then apply uniform scale around origin.
	minY := float32(math.Inf(1))
	for _, m := range meshes {
		for _, v := range m.positions {
			if v.Y < minY {
				minY = v.Y
			}
		}
	}
	scale := float32(opts.Scale)
	if !math.IsInf(float64(minY), 0) {
		for _, m := range meshes {
			for i := range m.positions {
				m.positions[i].X *= scale
				m.positions[i].Y = (m.positions[i].Y - minY) * scale
				m.positions[i].Z *= scale
			}
		}
	}

	clothCol, yarnCol := mlomClothAndYarnColors(opts.ClothColor)
	specs := []struct {
		mesh *mlomMesh
		mat  scenemodel.Material
	}{
		{
			mesh: &parts.frame,
			mat:  mlomFrameMaterial(opts.Finish),
		},
		{
			mesh: &parts.warp,
			mat: scenemodel.Material{
				Name:      "loom_warp_threads",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.80, Z: 0.71, W: 1},
				Roughness: 0.88,
				Metallic:  0.00,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: &parts.cloth,
			mat: scenemodel.Material{
				Name:      "loom_woven_cloth",
				BaseColor: clothCol,
				Roughness: 0.84,
				Metallic:  0.00,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: &parts.hardware,
			mat:  mlomHardwareMaterial(opts.Preset),
		},
		{
			mesh: &parts.prop,
			mat:  mlomPropMaterial(opts.Preset),
		},
		{
			mesh: &parts.yarn,
			mat: scenemodel.Material{
				Name:      "loom_wool_yarn",
				BaseColor: yarnCol,
				Roughness: 0.90,
				Metallic:  0.00,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
	}

	sceneParts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.mesh.positions) == 0 || len(sp.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(sceneParts))
		sceneParts = append(sceneParts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.mesh.positions,
				Normals:   sp.mesh.normals,
				UVs:       sp.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sp.mesh.positions, sp.mesh.normals, sp.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("loom")
	if err := root.AddChild(node); err != nil {
		return nil, mlomReport{}, fmt.Errorf("gen mesh loom: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"loom": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "loom",
			Parts:  sceneParts,
		}},
		Meshes:    len(sceneParts),
		Materials: len(sceneParts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sp := range sceneParts {
		totalVerts += len(sp.Mesh.Positions)
		totalTris += len(sp.Mesh.Indices) / 3
		for _, v := range sp.Mesh.Positions {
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

	rep := mlomReport{
		Preset:     opts.Preset,
		Scale:      opts.Scale,
		Bench:      opts.Bench,
		ClothColor: opts.ClothColor,
		Finish:     opts.Finish,
		Seed:       opts.Seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(sceneParts),
		BoundsMin:  mlomCleanVec3(bMin),
		BoundsMax:  mlomCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlomWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshloom-*.tmp")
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

func mlomWriteGLB(outPath string, opts mlomOptions) (mlomReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mlomReport{}, errors.New("gen mesh loom: output path is required")
	}
	built, rep, err := mlomBuild(opts)
	if err != nil {
		return mlomReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlomReport{}, fmt.Errorf("gen mesh loom: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlomReport{}, fmt.Errorf("gen mesh loom: mkdir: %w", err)
	}
	if err := mlomWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlomReport{}, fmt.Errorf("gen mesh loom: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
