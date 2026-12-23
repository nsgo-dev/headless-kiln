package meshcan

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

const (
	mcnnfDefaultStyle = "field"
	mcnnfDefaultElev  = 5.0
	mcnnfMinElev      = -5.0
	mcnnfMaxElev      = 25.0
	mcnnfDefaultAmmo  = true
	mcnnfDefaultSeed  = int64(1)
)

var MeshcannonfieldCommand = &clikit.Command{
	Name:    "meshcannonfield",
	Summary: "Generate procedural Napoleonic field cannon, naval broadside carronade, and fortress siege gun GLBs",
	Define:  mcnnfDefine,
}

type mcnnfOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Elev   float64
	Ammo   bool
	Seed   int64
}

type mcnnfReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Elev      float64    `json:"elev"`
	Ammo      bool       `json:"ammo"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcnnfResult struct {
	clikit.Result
	mcnnfReport
}

type mcnnfStyleSpec struct {
	barrelLen    float64
	breechRadius float64
	muzzleRadius float64
	boreRadius   float64
	trunnionY    float64
	trunnionZ    float64
}

func mcnnfStyleSpecFor(style string) (mcnnfStyleSpec, bool) {
	switch style {
	case "field":
		return mcnnfStyleSpec{
			barrelLen:    2.10,
			breechRadius: 0.145,
			muzzleRadius: 0.105,
			boreRadius:   0.062,
			trunnionY:    0.96,
			trunnionZ:    0.22,
		}, true
	case "naval":
		return mcnnfStyleSpec{
			barrelLen:    1.72,
			breechRadius: 0.185,
			muzzleRadius: 0.135,
			boreRadius:   0.082,
			trunnionY:    0.72,
			trunnionZ:    0.16,
		}, true
	case "fortress":
		return mcnnfStyleSpec{
			barrelLen:    2.75,
			breechRadius: 0.225,
			muzzleRadius: 0.162,
			boreRadius:   0.098,
			trunnionY:    1.18,
			trunnionZ:    0.28,
		}, true
	default:
		return mcnnfStyleSpec{}, false
	}
}

func mcnnfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		elev    float64
		ammo    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcnnfDefaultStyle, "artillery `style`: field, naval, or fortress")
	fs.Float64Var(&width, "width", 0, "overall `width` in meters (0 uses natural style width)")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` in meters (0 uses natural style depth)")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0 uses natural style height)")
	fs.Float64Var(&elev, "elev", mcnnfDefaultElev, "barrel elevation `degrees` in [-5, 25]")
	fs.BoolVar(&ammo, "ammo", mcnnfDefaultAmmo, "include stacked pyramid of cast-iron cannonballs and sponge-rammer rod beside carriage")
	fs.Int64Var(&seed, "seed", mcnnfDefaultSeed, "deterministic PRNG `seed` for subtle wood and shot variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cannonfield takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cannonfield needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if _, ok := mcnnfStyleSpecFor(style); !ok {
			return clikit.Usagef("-style must be field, naval, or fortress, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if visited["depth"] && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(elev) || math.IsInf(elev, 0) || elev < mcnnfMinElev || elev > mcnnfMaxElev {
			return clikit.Usagef("-elev must be finite and in [%g, %g], got %v", mcnnfMinElev, mcnnfMaxElev, elev)
		}

		opts := mcnnfOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Elev:   elev,
			Ammo:   ammo,
			Seed:   seed,
		}

		built, rep, err := mcnnfBuildScene(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh cannonfield: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh cannonfield: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh cannonfield: write %s: %w", outPath, err)
		}
		rep.Output = outPath

		doc := mcnnfResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcannonfield"},
			mcnnfReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, elev=%.1f, ammo=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Elev, rep.Ammo, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mcnnfRNG is a deterministic xorshift64* PRNG.
type mcnnfRNG struct {
	state uint64
}

func mcnnfNewRNG(seed int64) *mcnnfRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcnnfRNG{state: s}
}

func (r *mcnnfRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mcnnfRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mcnnfRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mcnnfVec3 struct {
	x, y, z float64
}

func mcnnfV(x, y, z float64) mcnnfVec3 {
	return mcnnfVec3{x: x, y: y, z: z}
}

func (v mcnnfVec3) add(o mcnnfVec3) mcnnfVec3 {
	return mcnnfVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mcnnfVec3) sub(o mcnnfVec3) mcnnfVec3 {
	return mcnnfVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mcnnfVec3) scale(s float64) mcnnfVec3 {
	return mcnnfVec3{v.x * s, v.y * s, v.z * s}
}

func (v mcnnfVec3) cross(o mcnnfVec3) mcnnfVec3 {
	return mcnnfVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mcnnfVec3) dot(o mcnnfVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mcnnfVec3) length() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mcnnfVec3) norm() mcnnfVec3 {
	l := v.length()
	if l < 1e-12 {
		return mcnnfVec3{0, 1, 0}
	}
	return mcnnfVec3{v.x / l, v.y / l, v.z / l}
}

func mcnnfOrthoBasis(axis mcnnfVec3) (mcnnfVec3, mcnnfVec3) {
	a := axis.norm()
	ref := mcnnfV(0, 1, 0)
	if math.Abs(a.dot(ref)) > 0.92 {
		ref = mcnnfV(1, 0, 0)
	}
	u := ref.cross(a).norm()
	v := a.cross(u).norm()
	return u, v
}

type mcnnfBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mcnnfBuf) addVert(p, n mcnnfVec3, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	b.normals = append(b.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mcnnfBuf) addTri(p0, p1, p2 mcnnfVec3) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	c := e1.cross(e2)
	if c.length() < 1e-10 {
		return
	}
	n := c.norm()
	uAxis := e1.norm()
	vAxis := n.cross(uAxis).norm()
	i0 := b.addVert(p0, n, 0, 0)
	i1 := b.addVert(p1, n, e1.length()*0.5, 0)
	i2 := b.addVert(p2, n, e2.dot(uAxis)*0.5, e2.dot(vAxis)*0.5)
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *mcnnfBuf) addQuad(p0, p1, p2, p3 mcnnfVec3) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	c := e1.cross(e2)
	if c.length() < 1e-10 {
		c = p2.sub(p0).cross(p3.sub(p0))
		if c.length() < 1e-10 {
			return
		}
	}
	n := c.norm()
	w := e1.length() * 0.5
	h := p3.sub(p0).length() * 0.5
	i0 := b.addVert(p0, n, 0, 0)
	i1 := b.addVert(p1, n, w, 0)
	i2 := b.addVert(p2, n, w, h)
	i3 := b.addVert(p3, n, 0, h)
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mcnnfBuf) addBox(cx, cy, cz, sx, sy, sz float64) {
	b.addOrientedBox(mcnnfV(cx, cy, cz), mcnnfV(1, 0, 0), mcnnfV(0, 1, 0), mcnnfV(0, 0, 1), sx, sy, sz)
}

func (b *mcnnfBuf) addOrientedBox(center, xAxis, yAxis, zAxis mcnnfVec3, sx, sy, sz float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	x := xAxis.norm().scale(sx * 0.5)
	y := yAxis.norm().scale(sy * 0.5)
	z := zAxis.norm().scale(sz * 0.5)

	p := func(dx, dy, dz float64) mcnnfVec3 {
		return center.add(x.scale(dx)).add(y.scale(dy)).add(z.scale(dz))
	}
	// +Z front
	b.addQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1))
	// -Z back
	b.addQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1))
	// +X right
	b.addQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1))
	// -X left
	b.addQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1))
	// +Y top
	b.addQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1))
	// -Y bottom
	b.addQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1))
}

func (b *mcnnfBuf) addBeam(p0, p1 mcnnfVec3, width, height float64) {
	d := p1.sub(p0)
	length := d.length()
	if length < 1e-6 {
		return
	}
	zAxis := d.norm()
	upRef := mcnnfV(0, 1, 0)
	if math.Abs(zAxis.dot(upRef)) > 0.96 {
		upRef = mcnnfV(1, 0, 0)
	}
	xAxis := upRef.cross(zAxis).norm()
	yAxis := zAxis.cross(xAxis).norm()
	mid := p0.add(p1).scale(0.5)
	b.addOrientedBox(mid, xAxis, yAxis, zAxis, width, height, length)
}

type mcnnfLathePt struct {
	z float64
	r float64
}

func (b *mcnnfBuf) addLathe(origin, axis mcnnfVec3, profile []mcnnfLathePt, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	a := axis.norm()
	uAxis, vAxis := mcnnfOrthoBasis(a)

	vCoord := 0.0
	for s := 0; s < len(profile)-1; s++ {
		p0 := profile[s]
		p1 := profile[s+1]
		dz := p1.z - p0.z
		dr := p1.r - p0.r
		segLen := math.Hypot(dz, dr)
		if segLen < 1e-8 || (p0.r < 1e-8 && p1.r < 1e-8) {
			continue
		}
		nr := dz / segLen
		nz := -dr / segLen
		vNext := vCoord + segLen*0.5

		for i := 0; i < segs; i++ {
			t0 := 2 * math.Pi * float64(i) / float64(segs)
			t1 := 2 * math.Pi * float64(i+1) / float64(segs)
			rad0 := uAxis.scale(math.Cos(t0)).add(vAxis.scale(math.Sin(t0)))
			rad1 := uAxis.scale(math.Cos(t1)).add(vAxis.scale(math.Sin(t1)))

			v00 := origin.add(a.scale(p0.z)).add(rad0.scale(p0.r))
			v10 := origin.add(a.scale(p0.z)).add(rad1.scale(p0.r))
			v11 := origin.add(a.scale(p1.z)).add(rad1.scale(p1.r))
			v01 := origin.add(a.scale(p1.z)).add(rad0.scale(p1.r))

			n0 := rad0.scale(nr).add(a.scale(nz)).norm()
			n1 := rad1.scale(nr).add(a.scale(nz)).norm()

			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			if p0.r < 1e-8 {
				nPole := a.scale(nz).norm()
				i0 := b.addVert(v00, nPole, (u0+u1)*0.5, vCoord)
				i1 := b.addVert(v11, n1, u1, vNext)
				i2 := b.addVert(v01, n0, u0, vNext)
				b.indices = append(b.indices, i0, i1, i2)
			} else if p1.r < 1e-8 {
				nPole := a.scale(nz).norm()
				i0 := b.addVert(v00, n0, u0, vCoord)
				i1 := b.addVert(v10, n1, u1, vCoord)
				i2 := b.addVert(v01, nPole, (u0+u1)*0.5, vNext)
				b.indices = append(b.indices, i0, i1, i2)
			} else {
				i0 := b.addVert(v00, n0, u0, vCoord)
				i1 := b.addVert(v10, n1, u1, vCoord)
				i2 := b.addVert(v11, n1, u1, vNext)
				i3 := b.addVert(v01, n0, u0, vNext)
				b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
			}
		}
		vCoord = vNext
	}
}

func (b *mcnnfBuf) addCylinder(p0, p1 mcnnfVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	d := p1.sub(p0)
	length := d.length()
	if length < 1e-7 || (r0 < 1e-7 && r1 < 1e-7) {
		return
	}
	prof := make([]mcnnfLathePt, 0, 4)
	if cap0 && r0 > 1e-7 {
		prof = append(prof, mcnnfLathePt{z: 0, r: 0})
	}
	prof = append(prof, mcnnfLathePt{z: 0, r: r0})
	prof = append(prof, mcnnfLathePt{z: length, r: r1})
	if cap1 && r1 > 1e-7 {
		prof = append(prof, mcnnfLathePt{z: length, r: 0})
	}
	b.addLathe(p0, d.norm(), prof, segs)
}

func (b *mcnnfBuf) addTorus(center, axis mcnnfVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 3 || minorSegs < 3 {
		return
	}
	a := axis.norm()
	uAxis, vAxis := mcnnfOrthoBasis(a)

	for i := 0; i < majorSegs; i++ {
		t0 := 2 * math.Pi * float64(i) / float64(majorSegs)
		t1 := 2 * math.Pi * float64(i+1) / float64(majorSegs)
		rad0 := uAxis.scale(math.Cos(t0)).add(vAxis.scale(math.Sin(t0)))
		rad1 := uAxis.scale(math.Cos(t1)).add(vAxis.scale(math.Sin(t1)))
		c0 := center.add(rad0.scale(majorR))
		c1 := center.add(rad1.scale(majorR))

		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)

		for j := 0; j < minorSegs; j++ {
			p0 := 2 * math.Pi * float64(j) / float64(minorSegs)
			p1 := 2 * math.Pi * float64(j+1) / float64(minorSegs)

			n00 := rad0.scale(math.Cos(p0)).add(a.scale(math.Sin(p0))).norm()
			n10 := rad1.scale(math.Cos(p0)).add(a.scale(math.Sin(p0))).norm()
			n11 := rad1.scale(math.Cos(p1)).add(a.scale(math.Sin(p1))).norm()
			n01 := rad0.scale(math.Cos(p1)).add(a.scale(math.Sin(p1))).norm()

			v00 := c0.add(n00.scale(minorR))
			v10 := c1.add(n10.scale(minorR))
			v11 := c1.add(n11.scale(minorR))
			v01 := c0.add(n01.scale(minorR))

			w0 := float64(j) / float64(minorSegs)
			w1 := float64(j+1) / float64(minorSegs)

			i0 := b.addVert(v00, n00, u0, w0)
			i1 := b.addVert(v10, n10, u1, w0)
			i2 := b.addVert(v11, n11, u1, w1)
			i3 := b.addVert(v01, n01, u0, w1)
			b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
		}
	}
}

func (b *mcnnfBuf) addSphere(center mcnnfVec3, radius float64, latSegs, lonSegs int) {
	if radius <= 1e-6 || latSegs < 3 || lonSegs < 4 {
		return
	}
	prof := make([]mcnnfLathePt, 0, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		phi := -math.Pi*0.5 + math.Pi*float64(i)/float64(latSegs)
		r := math.Cos(phi) * radius
		if i == 0 || i == latSegs {
			r = 0
		}
		prof = append(prof, mcnnfLathePt{
			z: math.Sin(phi) * radius,
			r: r,
		})
	}
	b.addLathe(center, mcnnfV(0, 1, 0), prof, lonSegs)
}

func (b *mcnnfBuf) addTubeAlongCurve(pts []mcnnfVec3, radius float64, radialSegs int) {
	if len(pts) < 2 || radius <= 1e-6 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		b.addCylinder(pts[i], pts[i+1], radius, radius, radialSegs, i == 0, i == len(pts)-2)
		if i > 0 {
			b.addSphere(pts[i], radius*1.02, 6, radialSegs)
		}
	}
}

type mcnnfGeom struct {
	barrel       mcnnfBuf
	bore         mcnnfBuf
	woodPrimary  mcnnfBuf
	woodTrim     mcnnfBuf
	ironHardware mcnnfBuf
	brassAccent  mcnnfBuf
	cannonball   mcnnfBuf
	rope         mcnnfBuf
	sponge       mcnnfBuf
}

func (g *mcnnfGeom) allBufs() []*mcnnfBuf {
	return []*mcnnfBuf{
		&g.barrel,
		&g.bore,
		&g.woodPrimary,
		&g.woodTrim,
		&g.ironHardware,
		&g.brassAccent,
		&g.cannonball,
		&g.rope,
		&g.sponge,
	}
}

func mcnnfMaterialsForStyle(style string) (barrel, bore, woodPrimary, woodTrim, ironHardware, brassAccent, cannonball, rope, sponge scenemodel.Material) {
	bore = scenemodel.Material{
		Name:      "cannon_bore_soot",
		BaseColor: math3d.Vec4{X: 0.05, Y: 0.05, Z: 0.06, W: 1},
		Metallic:  0.15,
		Roughness: 0.94,
	}
	ironHardware = scenemodel.Material{
		Name:      "cannon_wrought_iron",
		BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1},
		Metallic:  0.86,
		Roughness: 0.44,
	}
	brassAccent = scenemodel.Material{
		Name:      "cannon_brass_accent",
		BaseColor: math3d.Vec4{X: 0.80, Y: 0.63, Z: 0.26, W: 1},
		Metallic:  0.90,
		Roughness: 0.26,
	}
	cannonball = scenemodel.Material{
		Name:      "cannon_iron_shot",
		BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1},
		Metallic:  0.84,
		Roughness: 0.46,
	}
	rope = scenemodel.Material{
		Name:      "cannon_hemp_rope",
		BaseColor: math3d.Vec4{X: 0.63, Y: 0.53, Z: 0.35, W: 1},
		Metallic:  0.0,
		Roughness: 0.90,
	}
	sponge = scenemodel.Material{
		Name:      "cannon_rammer_wool",
		BaseColor: math3d.Vec4{X: 0.83, Y: 0.78, Z: 0.69, W: 1},
		Metallic:  0.0,
		Roughness: 0.94,
	}

	switch style {
	case "field":
		barrel = scenemodel.Material{
			Name:      "field_bronze_barrel",
			BaseColor: math3d.Vec4{X: 0.74, Y: 0.57, Z: 0.25, W: 1},
			Metallic:  0.88,
			Roughness: 0.28,
		}
		woodPrimary = scenemodel.Material{
			Name:      "field_carriage_oak",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.28, Z: 0.19, W: 1},
			Metallic:  0.0,
			Roughness: 0.78,
		}
		woodTrim = scenemodel.Material{
			Name:      "field_wheel_ash",
			BaseColor: math3d.Vec4{X: 0.47, Y: 0.35, Z: 0.21, W: 1},
			Metallic:  0.0,
			Roughness: 0.72,
		}
	case "naval":
		barrel = scenemodel.Material{
			Name:      "naval_cast_iron_barrel",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1},
			Metallic:  0.82,
			Roughness: 0.52,
		}
		woodPrimary = scenemodel.Material{
			Name:      "naval_carriage_red_oak",
			BaseColor: math3d.Vec4{X: 0.42, Y: 0.16, Z: 0.12, W: 1},
			Metallic:  0.0,
			Roughness: 0.74,
		}
		woodTrim = scenemodel.Material{
			Name:      "naval_truck_oak",
			BaseColor: math3d.Vec4{X: 0.48, Y: 0.36, Z: 0.24, W: 1},
			Metallic:  0.0,
			Roughness: 0.76,
		}
	case "fortress":
		barrel = scenemodel.Material{
			Name:      "fortress_siege_iron_barrel",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1},
			Metallic:  0.85,
			Roughness: 0.48,
		}
		woodPrimary = scenemodel.Material{
			Name:      "fortress_garrison_oak",
			BaseColor: math3d.Vec4{X: 0.25, Y: 0.19, Z: 0.14, W: 1},
			Metallic:  0.0,
			Roughness: 0.82,
		}
		woodTrim = scenemodel.Material{
			Name:      "fortress_sleeper_timber",
			BaseColor: math3d.Vec4{X: 0.35, Y: 0.27, Z: 0.19, W: 1},
			Metallic:  0.0,
			Roughness: 0.78,
		}
	}
	return
}

// mcnnfBuildBarrel constructs a turned, tapered, hollow-bore cannon barrel with
// decorative astragal reinforcement rings, flared muzzle swell, cascabel breech knob,
// and side trunnions pitched around the trunnion axis by elevDeg.
func mcnnfBuildBarrel(g *mcnnfGeom, spec mcnnfStyleSpec, style string, elevDeg float64) (breechPos mcnnfVec3, cascabelPos mcnnfVec3) {
	origin := mcnnfV(0, spec.trunnionY, spec.trunnionZ)
	rad := elevDeg * math.Pi / 180.0
	fwd := mcnnfV(0, math.Sin(rad), math.Cos(rad)).norm()
	up := mcnnfV(0, math.Cos(rad), -math.Sin(rad)).norm()
	right := mcnnfV(1, 0, 0)

	L := spec.barrelLen
	rB := spec.breechRadius
	rM := spec.muzzleRadius
	rBore := spec.boreRadius

	// Local Z along the barrel axis: trunnions sit at z = 0, breech at -0.40*L, muzzle at +0.60*L.
	zBreech := -0.40 * L
	zMuzzle := 0.60 * L
	zCascabel := zBreech - rB*1.22

	// Turned outer profile from cascabel button tip to muzzle face lip.
	profile := []mcnnfLathePt{
		{z: zCascabel - rB*0.36, r: 0},
		{z: zCascabel - rB*0.30, r: rB * 0.28},
		{z: zCascabel - rB*0.14, r: rB * 0.42},
		{z: zCascabel + rB*0.04, r: rB * 0.38},
		{z: zCascabel + rB*0.20, r: rB * 0.22},
		{z: zBreech - rB*0.42, r: rB * 0.34},
		{z: zBreech - rB*0.16, r: rB * 0.80},
		{z: zBreech, r: rB * 1.06}, // base ring
		{z: zBreech + 0.04*L, r: rB * 1.06},
		{z: zBreech + 0.055*L, r: rB * 0.98}, // first reinforce start
		{z: zBreech + 0.32*L, r: rB * 0.93},
		{z: zBreech + 0.335*L, r: rB * 0.99}, // first astragal ring
		{z: zBreech + 0.355*L, r: rB * 0.99},
		{z: zBreech + 0.37*L, r: rB * 0.88}, // second reinforce
		{z: zBreech + 0.56*L, r: rB * 0.82},
		{z: zBreech + 0.575*L, r: rB * 0.88}, // chase astragal ring
		{z: zBreech + 0.595*L, r: rB * 0.88},
		{z: zBreech + 0.61*L, r: rB * 0.77}, // chase taper
		{z: zMuzzle - 0.14*L, r: rM * 0.92},
		{z: zMuzzle - 0.12*L, r: rM * 1.02}, // muzzle neck astragal
		{z: zMuzzle - 0.10*L, r: rM * 0.92},
		{z: zMuzzle - 0.055*L, r: rM * 1.24}, // flared muzzle swell peak
		{z: zMuzzle - 0.025*L, r: rM * 1.18},
		{z: zMuzzle, r: rM * 1.04}, // muzzle face outer lip
		{z: zMuzzle, r: rBore},     // muzzle face inner bore lip
	}
	g.barrel.addLathe(origin, fwd, profile, 28)

	// Deep hollow bore interior (going backward from muzzle to breech chamber) in soot-blackened material.
	boreDepth := L * 0.86
	boreProfile := []mcnnfLathePt{
		{z: zMuzzle - 0.002, r: rBore},
		{z: zMuzzle - boreDepth, r: rBore * 0.96},
		{z: zMuzzle - boreDepth - rBore*0.35, r: 0},
	}
	g.bore.addLathe(origin, fwd, boreProfile, 24)

	// Decorative brass astragal accent bands around key reinforce junctions.
	bandZs := []struct {
		z float64
		r float64
	}{
		{zBreech + 0.02*L, rB * 1.08},
		{zBreech + 0.345*L, rB * 1.01},
		{zBreech + 0.585*L, rB * 0.90},
		{zMuzzle - 0.11*L, rM * 1.04},
	}
	for _, band := range bandZs {
		c := origin.add(fwd.scale(band.z))
		g.brassAccent.addTorus(c, fwd, band.r, rB*0.045, 24, 8)
	}

	// Side trunnions with rimbases along the X axis at local z = 0.
	trunnionR := rB * 0.34
	trunnionHalfSpan := rB*1.08 + trunnionR*1.45
	trunnionYOff := -rB * 0.14
	tCenter := origin.add(up.scale(trunnionYOff))
	g.barrel.addCylinder(
		tCenter.add(right.scale(-trunnionHalfSpan)),
		tCenter.add(right.scale(trunnionHalfSpan)),
		trunnionR, trunnionR, 18, true, true,
	)
	// Rimbases (flared shoulders where trunnions meet barrel).
	for _, side := range []float64{-1, 1} {
		p0 := tCenter.add(right.scale(side * rB * 0.72))
		p1 := tCenter.add(right.scale(side * rB * 1.08))
		g.barrel.addCylinder(p0, p1, trunnionR*1.28, trunnionR*1.12, 16, true, true)
	}

	// Touch-hole / vent field patch & front sight bead in brass.
	ventPos := origin.add(fwd.scale(zBreech + 0.09*L)).add(up.scale(rB * 0.97))
	g.brassAccent.addCylinder(ventPos, ventPos.add(up.scale(0.024)), rB*0.16, rB*0.13, 12, true, true)
	g.bore.addCylinder(ventPos.add(up.scale(0.018)), ventPos.add(up.scale(0.026)), rB*0.045, rB*0.045, 10, false, true)

	sightPos := origin.add(fwd.scale(zMuzzle - 0.055*L)).add(up.scale(rM * 1.22))
	g.brassAccent.addCylinder(sightPos, sightPos.add(up.scale(0.032)), 0.012, 0.004, 8, true, true)

	// Style-specific barrel ornaments.
	switch style {
	case "field":
		// Twin Napoleonic bronze lifting handles ("dolphins") atop the second reinforce.
		for _, side := range []float64{-1, 1} {
			xOff := side * rB * 0.32
			baseY := rB * 0.84
			pts := []mcnnfVec3{
				origin.add(fwd.scale(-0.08 * L)).add(up.scale(baseY)).add(right.scale(xOff)),
				origin.add(fwd.scale(-0.05 * L)).add(up.scale(baseY + rB*0.42)).add(right.scale(xOff)),
				origin.add(fwd.scale(0.05 * L)).add(up.scale(baseY + rB*0.42)).add(right.scale(xOff)),
				origin.add(fwd.scale(0.08 * L)).add(up.scale(baseY)).add(right.scale(xOff)),
			}
			g.brassAccent.addTubeAlongCurve(pts, rB*0.085, 10)
		}
	case "naval":
		// Heavy iron breeching-rope loop ring behind the cascabel.
		loopCenter := origin.add(fwd.scale(zCascabel - rB*0.46))
		g.ironHardware.addTorus(loopCenter, right, rB*0.36, rB*0.095, 18, 8)
	case "fortress":
		// Heavy forged iron breech reinforce band and rear sight notched leaf.
		rearSight := origin.add(fwd.scale(zBreech + 0.02*L)).add(up.scale(rB * 1.07))
		g.brassAccent.addOrientedBox(rearSight.add(up.scale(0.025)), right, up, fwd, 0.055, 0.05, 0.024)
	}

	breechPos = origin.add(fwd.scale(zBreech + 0.06*L)).add(up.scale(-rB * 0.96))
	cascabelPos = origin.add(fwd.scale(zCascabel - rB*0.30))
	return breechPos, cascabelPos
}

// mcnnfBuildSpokedWheel builds an authentic 12-spoke wooden artillery wheel with
// turned hub, iron hub bands, linchpin, wooden felloe rim, and outer wrought-iron tire.
func mcnnfBuildSpokedWheel(g *mcnnfGeom, cx, cy, cz, radius, rimWidth float64, sideSign float64, rng *mcnnfRNG) {
	center := mcnnfV(cx, cy, cz)
	axis := mcnnfV(1, 0, 0)
	tireThick := 0.024
	felloeThick := 0.072
	felloeMidR := radius - tireThick - felloeThick*0.5
	tireMidR := radius - tireThick*0.5

	// Outer wrought-iron tire band (hollow ring).
	g.ironHardware.addLathe(
		mcnnfV(cx-rimWidth*0.52, cy, cz),
		axis,
		[]mcnnfLathePt{
			{z: 0, r: radius - tireThick},
			{z: 0, r: radius},
			{z: rimWidth * 1.04, r: radius},
			{z: rimWidth * 1.04, r: radius - tireThick},
			{z: 0, r: radius - tireThick},
		},
		32,
	)

	// Wooden felloe rim inside the tire.
	g.woodTrim.addLathe(
		mcnnfV(cx-rimWidth*0.48, cy, cz),
		axis,
		[]mcnnfLathePt{
			{z: 0, r: radius - tireThick - felloeThick},
			{z: 0, r: radius - tireThick},
			{z: rimWidth * 0.96, r: radius - tireThick},
			{z: rimWidth * 0.96, r: radius - tireThick - felloeThick},
			{z: 0, r: radius - tireThick - felloeThick},
		},
		32,
	)

	// Turned wooden wheel hub (nave) extending slightly outward.
	hubHalf := rimWidth * 1.65
	g.woodPrimary.addLathe(
		mcnnfV(cx-hubHalf, cy, cz),
		axis,
		[]mcnnfLathePt{
			{z: 0, r: 0},
			{z: 0, r: radius * 0.14},
			{z: hubHalf * 0.55, r: radius * 0.21},
			{z: hubHalf * 1.00, r: radius * 0.23},
			{z: hubHalf * 1.45, r: radius * 0.20},
			{z: hubHalf * 2.00, r: radius * 0.13},
			{z: hubHalf * 2.00, r: 0},
		},
		20,
	)

	// Iron hub reinforcement bands & outer linchpin.
	for _, hOff := range []float64{-hubHalf * 0.78, hubHalf * 0.78} {
		g.ironHardware.addTorus(mcnnfV(cx+hOff, cy, cz), axis, radius*0.165, 0.012, 20, 8)
	}
	axleTip := mcnnfV(cx+sideSign*(hubHalf+0.045), cy, cz)
	g.ironHardware.addCylinder(center, axleTip, 0.036, 0.030, 12, false, true)
	g.ironHardware.addBox(axleTip.x-sideSign*0.02, cy, cz, 0.016, 0.11, 0.016)

	// 12 radial tapered wooden spokes with slight dish angle.
	const numSpokes = 12
	dishOff := sideSign * rimWidth * 0.18
	spokeStartR := radius * 0.17
	spokeEndR := felloeMidR - felloeThick*0.32
	rotPhase := rng.rangeF(0, 2*math.Pi/numSpokes)
	for i := 0; i < numSpokes; i++ {
		ang := rotPhase + 2*math.Pi*float64(i)/numSpokes
		dy := math.Cos(ang)
		dz := math.Sin(ang)
		p0 := mcnnfV(cx, cy+dy*spokeStartR, cz+dz*spokeStartR)
		p1 := mcnnfV(cx+dishOff, cy+dy*spokeEndR, cz+dz*spokeEndR)
		g.woodTrim.addCylinder(p0, p1, 0.026, 0.020, 8, true, true)
	}

	// Tire rivets/bolts around the rim.
	for i := 0; i < 6; i++ {
		ang := rotPhase + 2*math.Pi*float64(i)/6.0
		ry := cy + math.Cos(ang)*tireMidR
		rz := cz + math.Sin(ang)*tireMidR
		g.ironHardware.addSphere(mcnnfV(cx+sideSign*rimWidth*0.50, ry, rz), 0.012, 6, 8)
	}
}

// mcnnfBuildAmmoAndRammer places a wooden shot garland with a stacked pyramid of
// cast-iron cannonballs and a sponge-rammer rod beside the carriage.
func mcnnfBuildAmmoAndRammer(g *mcnnfGeom, shotX, shotZ, ballR, rammerX, rammerZ, rammerLen float64, rng *mcnnfRNG) {
	// Low wooden shot garland frame (3x3 square base tray) grounded at y = 0.
	spacing := ballR * 2.02
	traySize := spacing*3.0 + 0.08
	trayH := ballR * 0.55
	frameT := 0.045
	// Four perimeter rails of the garland frame.
	g.woodTrim.addBox(shotX, trayH*0.5, shotZ-traySize*0.5+frameT*0.5, traySize, trayH, frameT)
	g.woodTrim.addBox(shotX, trayH*0.5, shotZ+traySize*0.5-frameT*0.5, traySize, trayH, frameT)
	g.woodTrim.addBox(shotX-traySize*0.5+frameT*0.5, trayH*0.5, shotZ, frameT, trayH, traySize-frameT*2)
	g.woodTrim.addBox(shotX+traySize*0.5-frameT*0.5, trayH*0.5, shotZ, frameT, trayH, traySize-frameT*2)
	// Bottom floor plank.
	g.woodPrimary.addBox(shotX, 0.014, shotZ, traySize-frameT, 0.028, traySize-frameT)
	// Corner iron brackets.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			g.ironHardware.addBox(shotX+sx*(traySize*0.5-0.01), trayH*0.5, shotZ+sz*(traySize*0.5-0.01), 0.03, trayH+0.008, 0.03)
		}
	}

	// 14-ball square pyramid (3x3 base, 2x2 middle, 1 apex).
	baseY := 0.028 + ballR
	layerStepY := ballR * math.Sqrt2
	layers := []int{3, 2, 1}
	for li, n := range layers {
		y := baseY + float64(li)*layerStepY
		half := float64(n-1) * 0.5
		for ix := 0; ix < n; ix++ {
			for iz := 0; iz < n; iz++ {
				jx := rng.rangeF(-0.0015, 0.0015)
				jz := rng.rangeF(-0.0015, 0.0015)
				bx := shotX + (float64(ix)-half)*spacing + jx
				bz := shotZ + (float64(iz)-half)*spacing + jz
				g.cannonball.addSphere(mcnnfV(bx, y, bz), ballR, 12, 16)
			}
		}
	}

	// Sponge-rammer tool resting on two low wooden chocks beside the carriage.
	poleR := 0.020
	headR := ballR * 0.88
	yaw := rng.rangeF(-0.08, 0.08)
	pBack := mcnnfV(rammerX-math.Sin(yaw)*rammerLen*0.5, headR, rammerZ-math.Cos(yaw)*rammerLen*0.5)
	pFront := mcnnfV(rammerX+math.Sin(yaw)*rammerLen*0.5, headR, rammerZ+math.Cos(yaw)*rammerLen*0.5)
	dir := pFront.sub(pBack).norm()

	// Ash wooden pole shaft.
	g.woodTrim.addCylinder(pBack, pFront, poleR, poleR, 10, true, true)
	// Sheepskin/wool sponge swab at the front end.
	swabStart := pFront.sub(dir.scale(0.26))
	g.sponge.addLathe(
		swabStart,
		dir,
		[]mcnnfLathePt{
			{z: 0, r: poleR},
			{z: 0.03, r: headR * 1.05},
			{z: 0.12, r: headR * 1.12},
			{z: 0.22, r: headR * 1.04},
			{z: 0.26, r: headR * 0.65},
			{z: 0.28, r: 0},
		},
		14,
	)
	// Brass ferrule ring behind the sponge.
	g.brassAccent.addCylinder(swabStart.sub(dir.scale(0.035)), swabStart, poleR*1.28, poleR*1.28, 12, true, true)

	// Cylindrical wooden rammer head with iron band at the back end.
	ramHeadEnd := pBack.add(dir.scale(0.16))
	g.woodPrimary.addCylinder(pBack, ramHeadEnd, headR*0.92, headR*0.86, 14, true, true)
	g.ironHardware.addTorus(pBack.add(dir.scale(0.03)), dir, headR*0.92, 0.009, 14, 6)
}

func mcnnfBuildFieldCannon(g *mcnnfGeom, spec mcnnfStyleSpec, elevDeg float64, ammo bool, rng *mcnnfRNG) {
	breechPos, _ := mcnnfBuildBarrel(g, spec, "field", elevDeg)

	wheelR := 0.68
	axleY := wheelR
	axleZ := spec.trunnionZ
	wheelX := 0.86

	// Two tall 12-spoke iron-tired Napoleonic artillery wheels grounded at y = 0.
	mcnnfBuildSpokedWheel(g, -wheelX, axleY, axleZ, wheelR, 0.09, -1, rng)
	mcnnfBuildSpokedWheel(g, wheelX, axleY, axleZ, wheelR, 0.09, 1, rng)

	// Heavy oak axle-tree bed & iron under-strap.
	g.woodPrimary.addBox(0, axleY, axleZ, wheelX*1.92, 0.15, 0.17)
	g.ironHardware.addBox(0, axleY-0.082, axleZ, wheelX*1.96, 0.024, 0.13)
	for _, bx := range []float64{-0.52, -0.24, 0.24, 0.52} {
		g.ironHardware.addBox(bx, axleY, axleZ, 0.032, 0.17, 0.19)
	}

	// Split-trail / Gribeauval oak carriage cheeks sloping from trunnion bed to grounded trail shoe.
	cheekGapFront := spec.breechRadius * 1.18
	cheekGapRear := 0.14
	cheekThick := 0.095
	cheekH := 0.24
	trailEndZ := -1.85
	trailShoeY := 0.09

	for _, side := range []float64{-1, 1} {
		pFront := mcnnfV(side*(cheekGapFront+cheekThick*0.5), spec.trunnionY-0.11, axleZ+0.26)
		pMid := mcnnfV(side*(cheekGapFront+cheekThick*0.5), spec.trunnionY-0.16, axleZ-0.36)
		pRear := mcnnfV(side*(cheekGapRear+cheekThick*0.5), trailShoeY+0.05, trailEndZ)
		g.woodPrimary.addBeam(pFront, pMid, cheekThick, cheekH)
		g.woodPrimary.addBeam(pMid, pRear, cheekThick*0.92, cheekH*0.84)

		// Iron cap-square arch locking the trunnion into the cheek notch.
		tx := side * (cheekGapFront + cheekThick*0.5)
		ty := spec.trunnionY - spec.breechRadius*0.14
		g.ironHardware.addBox(tx, ty+0.075, axleZ, cheekThick+0.022, 0.028, 0.16)
		g.ironHardware.addCylinder(mcnnfV(tx, ty-0.05, axleZ-0.07), mcnnfV(tx, ty+0.10, axleZ-0.07), 0.014, 0.014, 8, true, true)
		g.ironHardware.addCylinder(mcnnfV(tx, ty-0.05, axleZ+0.07), mcnnfV(tx, ty+0.10, axleZ+0.07), 0.014, 0.014, 8, true, true)

		// Iron cheek reinforcing straps & bolt heads.
		g.ironHardware.addBeam(pFront.add(mcnnfV(0, cheekH*0.5, 0)), pMid.add(mcnnfV(0, cheekH*0.5, 0)), cheekThick+0.014, 0.018)
		g.ironHardware.addBeam(pMid.add(mcnnfV(0, cheekH*0.42, 0)), pRear.add(mcnnfV(0, cheekH*0.42, 0)), cheekThick*0.92+0.014, 0.018)
	}

	// Front breast transom, middle elevating transom, and rear trail transom.
	g.woodPrimary.addBox(0, spec.trunnionY-0.15, axleZ+0.18, cheekGapFront*2.1, 0.18, 0.12)
	elevTransomY := spec.trunnionY - 0.34
	elevTransomZ := breechPos.z
	g.woodPrimary.addBox(0, elevTransomY, elevTransomZ, cheekGapFront*2.0, 0.14, 0.20)
	g.woodPrimary.addBox(0, trailShoeY+0.03, trailEndZ+0.12, (cheekGapRear+cheekThick)*2.0, 0.16, 0.32)

	// Grounded iron trail-plate shoe and lunette towing ring at the tail.
	g.ironHardware.addBox(0, 0.018, trailEndZ+0.10, (cheekGapRear+cheekThick)*2.1, 0.036, 0.36)
	g.ironHardware.addTorus(mcnnfV(0, 0.06, trailEndZ-0.11), mcnnfV(0, 1, 0), 0.085, 0.020, 16, 8)

	// Trail aiming handspike / trail-spike inserted at the rear of the trail.
	hsStart := mcnnfV(0, trailShoeY+0.08, trailEndZ+0.06)
	hsEnd := mcnnfV(0.08, trailShoeY+0.44, trailEndZ-0.92)
	g.woodTrim.addCylinder(hsStart, hsEnd, 0.028, 0.022, 10, true, true)
	g.ironHardware.addCylinder(hsStart.sub(mcnnfV(0, 0.02, -0.05)), hsStart.add(mcnnfV(0, 0.02, -0.08)), 0.034, 0.034, 10, true, true)

	// Brass elevating screw and 4-spoke cross-handle supporting the breech.
	screwBottom := mcnnfV(0, elevTransomY-0.16, elevTransomZ)
	screwTop := mcnnfV(0, breechPos.y, elevTransomZ)
	g.brassAccent.addCylinder(screwBottom, screwTop, 0.024, 0.024, 12, true, true)
	g.brassAccent.addCylinder(mcnnfV(0, elevTransomY+0.06, elevTransomZ), mcnnfV(0, elevTransomY+0.11, elevTransomZ), 0.055, 0.055, 14, true, true)
	// 4-spoke elevating handwheel below transom.
	wheelY := elevTransomY - 0.13
	g.brassAccent.addTorus(mcnnfV(0, wheelY, elevTransomZ), mcnnfV(0, 1, 0), 0.11, 0.014, 18, 8)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		pOut := mcnnfV(math.Cos(ang)*0.11, wheelY, elevTransomZ+math.Sin(ang)*0.11)
		g.brassAccent.addCylinder(mcnnfV(0, wheelY, elevTransomZ), pOut, 0.011, 0.011, 8, true, true)
	}

	// Side lashing rope coiled on a cheek hook.
	g.rope.addTorus(mcnnfV(-cheekGapFront-cheekThick-0.05, axleY+0.12, axleZ-0.30), mcnnfV(1, 0, 0), 0.10, 0.022, 16, 8)

	if ammo {
		// Tucked beside the rear trail within the wheel width envelope.
		mcnnfBuildAmmoAndRammer(g, 0.56, -0.95, 0.060, -0.60, -0.82, 1.95, rng)
	}
}

func mcnnfBuildNavalCannon(g *mcnnfGeom, spec mcnnfStyleSpec, elevDeg float64, ammo bool, rng *mcnnfRNG) {
	breechPos, cascabelPos := mcnnfBuildBarrel(g, spec, "naval", elevDeg)

	frontTruckR := 0.165
	rearTruckR := 0.145
	truckThick := 0.10
	frontAxleZ := spec.trunnionZ + 0.16
	rearAxleZ := spec.trunnionZ - 0.78
	truckX := 0.44

	// Four solid thick wooden naval trucks (wheels) grounded at y = 0.
	for _, side := range []float64{-1, 1} {
		// Front solid wooden truck.
		g.woodTrim.addCylinder(
			mcnnfV(side*(truckX-truckThick*0.5), frontTruckR, frontAxleZ),
			mcnnfV(side*(truckX+truckThick*0.5), frontTruckR, frontAxleZ),
			frontTruckR, frontTruckR, 24, true, true,
		)
		g.ironHardware.addTorus(mcnnfV(side*truckX, frontTruckR, frontAxleZ), mcnnfV(1, 0, 0), frontTruckR-0.01, 0.012, 24, 6)
		// Rear solid wooden truck.
		g.woodTrim.addCylinder(
			mcnnfV(side*(truckX-truckThick*0.5), rearTruckR, rearAxleZ),
			mcnnfV(side*(truckX+truckThick*0.5), rearTruckR, rearAxleZ),
			rearTruckR, rearTruckR, 24, true, true,
		)
		g.ironHardware.addTorus(mcnnfV(side*truckX, rearTruckR, rearAxleZ), mcnnfV(1, 0, 0), rearTruckR-0.01, 0.012, 24, 6)

		// Iron axle hubs & linchpins.
		g.ironHardware.addCylinder(
			mcnnfV(side*(truckX+truckThick*0.5), frontTruckR, frontAxleZ),
			mcnnfV(side*(truckX+truckThick*0.5+0.055), frontTruckR, frontAxleZ),
			0.034, 0.028, 10, false, true,
		)
		g.ironHardware.addCylinder(
			mcnnfV(side*(truckX+truckThick*0.5), rearTruckR, rearAxleZ),
			mcnnfV(side*(truckX+truckThick*0.5+0.055), rearTruckR, rearAxleZ),
			0.032, 0.026, 10, false, true,
		)
	}

	// Front and rear heavy oak axle-trees.
	g.woodPrimary.addBox(0, frontTruckR+0.02, frontAxleZ, truckX*2.05, 0.14, 0.16)
	g.woodPrimary.addBox(0, rearTruckR+0.02, rearAxleZ, truckX*2.05, 0.13, 0.16)

	// Stepped wooden naval gun carriage cheeks (classic 3-step descending side profile).
	cheekX := spec.breechRadius*1.08 + 0.055
	cheekT := 0.095
	baseY := frontTruckR + 0.09
	stepH := spec.trunnionY - baseY - 0.04
	for _, side := range []float64{-1, 1} {
		cx := side * cheekX
		// Step 1 (front trunnion block).
		g.woodPrimary.addBox(cx, baseY+stepH*0.5, frontAxleZ-0.04, cheekT, stepH, 0.48)
		// Step 2 (middle step).
		g.woodPrimary.addBox(cx, baseY+stepH*0.38, frontAxleZ-0.46, cheekT, stepH*0.76, 0.36)
		// Step 3 (rear step).
		g.woodPrimary.addBox(cx, baseY+stepH*0.26, rearAxleZ-0.04, cheekT, stepH*0.52, 0.38)

		// Iron cap-square locking trunnion.
		ty := spec.trunnionY - spec.breechRadius*0.14
		g.ironHardware.addBox(cx, ty+0.085, spec.trunnionZ, cheekT+0.024, 0.030, 0.18)

		// Breeching-rope side iron eye-bolts & heavy rings.
		ringPos := mcnnfV(side*(cheekX+cheekT*0.5+0.045), baseY+stepH*0.42, frontAxleZ-0.42)
		g.ironHardware.addTorus(ringPos, mcnnfV(0, 0, 1), 0.055, 0.015, 14, 8)
		rearRing := mcnnfV(side*(cheekX+cheekT*0.5+0.045), baseY+stepH*0.24, rearAxleZ-0.05)
		g.ironHardware.addTorus(rearRing, mcnnfV(0, 0, 1), 0.048, 0.014, 14, 8)
	}

	// Front breast transom and bottom bed stool.
	g.woodPrimary.addBox(0, baseY+stepH*0.34, frontAxleZ+0.12, cheekX*1.95, stepH*0.62, 0.14)
	stoolY := baseY + 0.11
	g.woodPrimary.addBox(0, stoolY, (frontAxleZ+rearAxleZ)*0.5-0.08, cheekX*1.92, 0.075, 0.88)

	// Wooden elevation wedge (quoin) with handle sitting on the stool under the breech.
	quoinShift := (elevDeg - 5.0) * 0.005
	quoinZ := breechPos.z - 0.04 + quoinShift
	quoinH := math.Max(0.08, breechPos.y-(stoolY+0.038))
	g.woodTrim.addBox(0, stoolY+0.038+quoinH*0.5, quoinZ, 0.18, quoinH, 0.28)
	g.woodTrim.addCylinder(
		mcnnfV(0, stoolY+0.038+quoinH*0.5, quoinZ-0.14),
		mcnnfV(0, stoolY+0.038+quoinH*0.5, quoinZ-0.25),
		0.020, 0.016, 10, true, true,
	)

	// Heavy hemp breeching rope looping from left ring through cascabel ring to right ring.
	ropePts := []mcnnfVec3{
		mcnnfV(-(cheekX + cheekT*0.5 + 0.06), baseY+stepH*0.42, frontAxleZ-0.42),
		mcnnfV(-(cheekX + 0.14), baseY+stepH*0.30, rearAxleZ-0.18),
		mcnnfV(-0.16, cascabelPos.y-0.05, cascabelPos.z-0.10),
		cascabelPos.add(mcnnfV(0, -0.02, -0.04)),
		mcnnfV(0.16, cascabelPos.y-0.05, cascabelPos.z-0.10),
		mcnnfV(cheekX+0.14, baseY+stepH*0.30, rearAxleZ-0.18),
		mcnnfV(cheekX+cheekT*0.5+0.06, baseY+stepH*0.42, frontAxleZ-0.42),
	}
	g.rope.addTubeAlongCurve(ropePts, 0.028, 10)

	if ammo {
		mcnnfBuildAmmoAndRammer(g, 0.62, rearAxleZ+0.12, 0.070, -0.62, rearAxleZ+0.35, 1.65, rng)
	}
}

func mcnnfBuildFortressCannon(g *mcnnfGeom, spec mcnnfStyleSpec, elevDeg float64, ammo bool, rng *mcnnfRNG) {
	breechPos, _ := mcnnfBuildBarrel(g, spec, "fortress", elevDeg)

	// Heavy cast-iron traverse rollers grounded at y = 0 supporting a garrison traverse platform.
	rollerR := 0.14
	frontRollerZ := spec.trunnionZ + 0.42
	rearRollerZ := spec.trunnionZ - 1.28
	railX := 0.56

	for _, side := range []float64{-1, 1} {
		// Front & rear wide cast-iron traverse rollers.
		g.ironHardware.addCylinder(
			mcnnfV(side*(railX-0.09), rollerR, frontRollerZ),
			mcnnfV(side*(railX+0.09), rollerR, frontRollerZ),
			rollerR, rollerR, 22, true, true,
		)
		g.ironHardware.addCylinder(
			mcnnfV(side*(railX-0.09), rollerR, rearRollerZ),
			mcnnfV(side*(railX+0.09), rollerR, rearRollerZ),
			rollerR, rollerR, 22, true, true,
		)
		// Heavy timber traverse chassis rails resting on roller axles.
		g.woodTrim.addBox(side*railX, rollerR*2.0+0.09, (frontRollerZ+rearRollerZ)*0.5, 0.22, 0.18, frontRollerZ-rearRollerZ+0.44)
		// Iron top track plates on the chassis rails.
		g.ironHardware.addBox(side*railX, rollerR*2.0+0.19, (frontRollerZ+rearRollerZ)*0.5, 0.20, 0.024, frontRollerZ-rearRollerZ+0.42)
	}
	// Transverse platform sleepers & front traverse pintle bracket.
	for _, sz := range []float64{frontRollerZ, (frontRollerZ + rearRollerZ) * 0.5, rearRollerZ} {
		g.woodTrim.addBox(0, rollerR*2.0+0.06, sz, railX*2.2, 0.14, 0.20)
	}
	g.ironHardware.addCylinder(mcnnfV(0, 0, frontRollerZ+0.26), mcnnfV(0, rollerR*2.0+0.18, frontRollerZ+0.26), 0.075, 0.065, 16, true, true)

	// Upper heavy iron-strapped bastion garrison carriage resting on the traverse rails.
	platTopY := rollerR*2.0 + 0.20
	cheekX := spec.breechRadius*1.08 + 0.075
	cheekT := 0.13
	cheekTopY := spec.trunnionY - 0.06
	cheekH := cheekTopY - platTopY

	for _, side := range []float64{-1, 1} {
		cx := side * cheekX
		// Tall heavy oak garrison cheek.
		g.woodPrimary.addBox(cx, platTopY+cheekH*0.5, spec.trunnionZ-0.12, cheekT, cheekH, 0.86)
		// Sloped rear buttress cheek.
		pTop := mcnnfV(cx, platTopY+cheekH*0.72, spec.trunnionZ-0.50)
		pBot := mcnnfV(cx, platTopY+0.18, rearRollerZ+0.12)
		g.woodPrimary.addBeam(pTop, pBot, cheekT, 0.34)

		// Bolted wrought-iron vertical & diagonal straps binding the garrison carriage.
		for _, sz := range []float64{spec.trunnionZ + 0.24, spec.trunnionZ - 0.02, spec.trunnionZ - 0.36} {
			g.ironHardware.addBox(cx, platTopY+cheekH*0.5, sz, cheekT+0.026, cheekH+0.02, 0.055)
		}
		// Iron cap-square locking the massive siege trunnion.
		ty := spec.trunnionY - spec.breechRadius*0.14
		g.ironHardware.addBox(cx, ty+0.10, spec.trunnionZ, cheekT+0.03, 0.038, 0.24)
		// Iron side recoil rollers.
		g.ironHardware.addCylinder(
			mcnnfV(side*(cheekX-0.08), platTopY+0.09, spec.trunnionZ+0.14),
			mcnnfV(side*(cheekX+0.08), platTopY+0.09, spec.trunnionZ+0.14),
			0.09, 0.09, 16, true, true,
		)
	}

	// Front & rear heavy transoms and dual elevating screw mechanism.
	g.woodPrimary.addBox(0, platTopY+cheekH*0.45, spec.trunnionZ+0.18, cheekX*1.92, cheekH*0.55, 0.18)
	elevBarY := platTopY + 0.28
	g.woodPrimary.addBox(0, elevBarY, breechPos.z, cheekX*1.92, 0.16, 0.26)
	g.brassAccent.addCylinder(mcnnfV(0, elevBarY-0.12, breechPos.z), mcnnfV(0, breechPos.y, breechPos.z), 0.032, 0.032, 14, true, true)
	g.brassAccent.addTorus(mcnnfV(0, elevBarY+0.10, breechPos.z), mcnnfV(0, 1, 0), 0.14, 0.018, 20, 8)

	// Iron-hooped wooden black-powder keg resting on the ground beside the fortress carriage.
	kegX := -0.96
	kegZ := rearRollerZ + 0.18
	kegH := 0.56
	kegR := 0.19
	g.woodTrim.addLathe(
		mcnnfV(kegX, 0, kegZ),
		mcnnfV(0, 1, 0),
		[]mcnnfLathePt{
			{z: 0, r: 0},
			{z: 0, r: kegR * 0.84},
			{z: kegH * 0.20, r: kegR * 0.96},
			{z: kegH * 0.50, r: kegR},
			{z: kegH * 0.80, r: kegR * 0.96},
			{z: kegH, r: kegR * 0.84},
			{z: kegH, r: 0},
		},
		20,
	)
	for _, frac := range []float64{0.12, 0.34, 0.66, 0.88} {
		hoopR := kegR * (0.86 + 0.14*math.Sin(frac*math.Pi))
		g.ironHardware.addTorus(mcnnfV(kegX, kegH*frac, kegZ), mcnnfV(0, 1, 0), hoopR, 0.011, 20, 6)
	}
	// Hemp lashing rope coiled near the front pintle.
	g.rope.addTorus(mcnnfV(0.84, 0.035, frontRollerZ-0.10), mcnnfV(0, 1, 0), 0.14, 0.028, 18, 8)

	if ammo {
		mcnnfBuildAmmoAndRammer(g, 0.92, rearRollerZ+0.25, 0.082, -0.95, spec.trunnionZ-0.15, 2.35, rng)
	}
}

func mcnnfCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e4) / 1e4
}

func mcnnfCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcnnfCleanFloat(v[0]), mcnnfCleanFloat(v[1]), mcnnfCleanFloat(v[2])}
}

func mcnnfBuildScene(opts mcnnfOptions) (*scenemodel.Built, mcnnfReport, error) {
	spec, ok := mcnnfStyleSpecFor(opts.Style)
	if !ok {
		return nil, mcnnfReport{}, fmt.Errorf("gen mesh cannonfield: unknown style %q", opts.Style)
	}

	rng := mcnnfNewRNG(opts.Seed)
	var geom mcnnfGeom

	switch opts.Style {
	case "field":
		mcnnfBuildFieldCannon(&geom, spec, opts.Elev, opts.Ammo, rng)
	case "naval":
		mcnnfBuildNavalCannon(&geom, spec, opts.Elev, opts.Ammo, rng)
	case "fortress":
		mcnnfBuildFortressCannon(&geom, spec, opts.Elev, opts.Ammo, rng)
	}

	// Measure raw bounds.
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, buf := range geom.allBufs() {
		for _, p := range buf.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}

	rawW := maxX - minX
	rawH := maxY - minY
	rawD := maxZ - minZ
	if rawW <= 0 || rawH <= 0 || rawD <= 0 {
		return nil, mcnnfReport{}, fmt.Errorf("gen mesh cannonfield: generated empty geometry")
	}

	// Apply explicit axis scales if requested; otherwise preserve natural real-world dimensions.
	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 {
		sx = opts.Width / rawW
	}
	if opts.Height > 0 {
		sy = opts.Height / rawH
	}
	if opts.Depth > 0 {
		sz = opts.Depth / rawD
	}

	cx := (minX + maxX) * 0.5
	cz := (minZ + maxZ) * 0.5

	// Center X/Z, ground Y to 0, apply scaling, and re-normalize normals with inverse-transpose.
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, buf := range geom.allBufs() {
		for i := range buf.positions {
			p := buf.positions[i]
			buf.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := buf.normals[i]
			nn := mcnnfV(float64(n.X)*invSX, float64(n.Y)*invSY, float64(n.Z)*invSZ).norm()
			buf.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
		}
	}

	barrelMat, boreMat, woodPrimaryMat, woodTrimMat, ironMat, brassMat, ballMat, ropeMat, spongeMat :=
		mcnnfMaterialsForStyle(opts.Style)

	type mcnnfSlot struct {
		mesh *mcnnfBuf
		mat  scenemodel.Material
	}
	slots := []mcnnfSlot{
		{&geom.barrel, barrelMat},
		{&geom.bore, boreMat},
		{&geom.woodPrimary, woodPrimaryMat},
		{&geom.woodTrim, woodTrimMat},
		{&geom.ironHardware, ironMat},
		{&geom.brassAccent, brassMat},
		{&geom.cannonball, ballMat},
		{&geom.rope, ropeMat},
		{&geom.sponge, spongeMat},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   sl.mesh.indices,
			},
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
		nextID++

		totalVerts += len(sl.mesh.positions)
		totalTris += len(sl.mesh.indices) / 3
		for _, v := range sl.mesh.positions {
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

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cannonfield")
	if err := root.AddChild(node); err != nil {
		return nil, mcnnfReport{}, fmt.Errorf("gen mesh cannonfield: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cannonfield": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cannonfield",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	cleanMin := mcnnfCleanVec3(bMin)
	cleanMax := mcnnfCleanVec3(bMax)
	rep := mcnnfReport{
		Style:     opts.Style,
		Width:     mcnnfCleanFloat(cleanMax[0] - cleanMin[0]),
		Depth:     mcnnfCleanFloat(cleanMax[2] - cleanMin[2]),
		Height:    mcnnfCleanFloat(cleanMax[1] - cleanMin[1]),
		Elev:      opts.Elev,
		Ammo:      opts.Ammo,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: cleanMin,
		BoundsMax: cleanMax,
	}
	return built, rep, nil
}
