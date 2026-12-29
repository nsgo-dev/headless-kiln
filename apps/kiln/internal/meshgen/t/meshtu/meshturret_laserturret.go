package meshtu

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
	mlsrtStyleSentry  = "sentry"
	mlsrtStyleCeiling = "ceiling"
	mlsrtStyleOrbital = "orbital"

	mlsrtMatMilitary   = "military"
	mlsrtMatStealth    = "stealth"
	mlsrtMatCeramic    = "ceramic"
	mlsrtMatIndustrial = "industrial"
	mlsrtMatOrbital    = "orbital"

	mlsrtDefaultStyle    = mlsrtStyleSentry
	mlsrtDefaultMaterial = mlsrtMatMilitary
	mlsrtDefaultYaw      = 0.0
	mlsrtDefaultElev     = 8.0
	mlsrtDefaultLit      = true
	mlsrtDefaultSeed     = int64(1)

	mlsrtMinDim  = 0.30
	mlsrtMaxDim  = 25.0
	mlsrtMinYaw  = -180.0
	mlsrtMaxYaw  = 180.0
	mlsrtMinElev = -45.0
	mlsrtMaxElev = 75.0
)

// mlsrtCommand builds the laser-sentry, laser-ceiling and laser-orbital types of kiln gen mesh turret, the models kiln gen mesh laserturret made before it was merged into turret.
var mlsrtCommand = &clikit.Command{
	Name:   "meshturret",
	Define: mlsrtDefine,
}

type mlsrtOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Yaw      float64
	Elev     float64
	Lit      bool
	Material string
	Seed     int64
}

type mlsrtReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"type"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Yaw         float64    `json:"yaw"`
	Elev        float64    `json:"elev"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Material    string     `json:"material"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mlsrtResult struct {
	clikit.Result
	mlsrtReport
}

func mlsrtValidStyle(s string) bool {
	switch s {
	case mlsrtStyleSentry, mlsrtStyleCeiling, mlsrtStyleOrbital:
		return true
	default:
		return false
	}
}

func mlsrtValidMaterial(s string) bool {
	switch s {
	case mlsrtMatMilitary, mlsrtMatStealth, mlsrtMatCeramic, mlsrtMatIndustrial, mlsrtMatOrbital:
		return true
	default:
		return false
	}
}

func mlsrtStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case mlsrtStyleCeiling:
		return 0.95, 1.10, 1.15
	case mlsrtStyleOrbital:
		return 3.60, 4.40, 3.80
	default:
		return 1.15, 1.45, 1.55
	}
}

func mlsrtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		yaw      float64
		elev     float64
		lit      bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "type", mlsrtDefaultStyle, "laser turret `type`: sentry, ceiling, or orbital")
	fs.Float64Var(&width, "width", 0, "overall footprint `width` in meters (0.30..25; 0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall footprint `depth` in meters (0.30..25; 0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall turret `height` in meters (0.30..25; 0 uses style default)")
	fs.Float64Var(&yaw, "yaw", mlsrtDefaultYaw, "turret azimuth `degrees` (-180..180)")
	fs.Float64Var(&elev, "elev", mlsrtDefaultElev, "barrel elevation `degrees` (-45..75)")
	fs.BoolVar(&lit, "lit", mlsrtDefaultLit, "enable glowing energy capacitor cells, focusing crystal aperture, and targeting optic")
	fs.StringVar(&material, "material", mlsrtDefaultMaterial, "armor material `preset`: military, stealth, ceramic, industrial, or orbital")
	fs.Int64Var(&seed, "seed", mlsrtDefaultSeed, "deterministic PRNG `seed` for panel greebles, bolts, and conduit variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh turret takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh turret needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mlsrtValidStyle(styleNorm) {
			return clikit.Usagef("-type must be sentry, ceiling, or orbital, got %q", style)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if !mlsrtValidMaterial(matNorm) {
			return clikit.Usagef("-material must be military, stealth, ceramic, industrial, or orbital, got %q", material)
		}

		widthSet, depthSet, heightSet := false, false, false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthSet = true
			case "depth":
				depthSet = true
			case "height":
				heightSet = true
			}
		})

		defW, defD, defH := mlsrtStyleDefaults(styleNorm)
		if !widthSet {
			width = defW
		}
		if !depthSet {
			depth = defD
		}
		if !heightSet {
			height = defH
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mlsrtMinDim || width > mlsrtMaxDim {
			return clikit.Usagef("-width must be finite and in [%.2f, %.1f], got %v", mlsrtMinDim, mlsrtMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mlsrtMinDim || depth > mlsrtMaxDim {
			return clikit.Usagef("-depth must be finite and in [%.2f, %.1f], got %v", mlsrtMinDim, mlsrtMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mlsrtMinDim || height > mlsrtMaxDim {
			return clikit.Usagef("-height must be finite and in [%.2f, %.1f], got %v", mlsrtMinDim, mlsrtMaxDim, height)
		}
		if math.IsNaN(yaw) || math.IsInf(yaw, 0) || yaw < mlsrtMinYaw || yaw > mlsrtMaxYaw {
			return clikit.Usagef("-yaw must be finite and in [%.0f, %.0f], got %v", mlsrtMinYaw, mlsrtMaxYaw, yaw)
		}
		if math.IsNaN(elev) || math.IsInf(elev, 0) || elev < mlsrtMinElev || elev > mlsrtMaxElev {
			return clikit.Usagef("-elev must be finite and in [%.0f, %.0f], got %v", mlsrtMinElev, mlsrtMaxElev, elev)
		}

		opts := mlsrtOptions{
			Style:    styleNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Yaw:      yaw,
			Elev:     elev,
			Lit:      lit,
			Material: matNorm,
			Seed:     seed,
		}

		rep, err := mlsrtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlsrtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshturret"},
			mlsrtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (type=%s, material=%s, yaw=%.1f, elev=%.1f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Yaw, rep.Elev, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG and rigid 3D transforms
// -----------------------------------------------------------------------------

type mlsrtRNG struct {
	state uint64
}

func mlsrtNewRNG(seed int64) *mlsrtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mlsrtRNG{state: s}
}

func (r *mlsrtRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mlsrtRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mlsrtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mlsrtRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

type mlsrtXform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mlsrtIdentity() mlsrtXform {
	return mlsrtXform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mlsrtTranslate(x, y, z float64) mlsrtXform {
	t := mlsrtIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mlsrtRotX(rad float64) mlsrtXform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mlsrtXform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mlsrtRotY(rad float64) mlsrtXform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mlsrtXform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mlsrtRotZ(rad float64) mlsrtXform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mlsrtXform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mlsrtXform) dir(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mlsrtXform) pt(x, y, z float64) [3]float64 {
	v := t.dir(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mlsrtXform) mul(o mlsrtXform) mlsrtXform {
	return mlsrtXform{
		pos:   t.pt(o.pos[0], o.pos[1], o.pos[2]),
		right: t.dir(o.right[0], o.right[1], o.right[2]),
		up:    t.dir(o.up[0], o.up[1], o.up[2]),
		fwd:   t.dir(o.fwd[0], o.fwd[1], o.fwd[2]),
	}
}

func mlsrtNormalize(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mlsrtCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mlsrtDegToRad(deg float64) float64 {
	return deg * math.Pi / 180.0
}

// -----------------------------------------------------------------------------
// Submesh builder and geometry primitives
// -----------------------------------------------------------------------------

type mlsrtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mlsrtBuckets struct {
	armor     *mlsrtSubmesh
	frame     *mlsrtSubmesh
	heatsink  *mlsrtSubmesh
	chrome    *mlsrtSubmesh
	drum      *mlsrtSubmesh
	accent    *mlsrtSubmesh
	optic     *mlsrtSubmesh
	crystal   *mlsrtSubmesh
	capacitor *mlsrtSubmesh
	sensor    *mlsrtSubmesh
}

func mlsrtNewBuckets() *mlsrtBuckets {
	return &mlsrtBuckets{
		armor:     &mlsrtSubmesh{},
		frame:     &mlsrtSubmesh{},
		heatsink:  &mlsrtSubmesh{},
		chrome:    &mlsrtSubmesh{},
		drum:      &mlsrtSubmesh{},
		accent:    &mlsrtSubmesh{},
		optic:     &mlsrtSubmesh{},
		crystal:   &mlsrtSubmesh{},
		capacitor: &mlsrtSubmesh{},
		sensor:    &mlsrtSubmesh{},
	}
}

func (b *mlsrtBuckets) all() []*mlsrtSubmesh {
	return []*mlsrtSubmesh{
		b.armor, b.frame, b.heatsink, b.chrome, b.drum,
		b.accent, b.optic, b.crystal, b.capacitor, b.sensor,
	}
}

func (m *mlsrtSubmesh) addVertex(p, n [3]float64, u, v float64) uint32 {
	nn := mlsrtNormalize(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mlsrtSubmesh) addQuad(xf mlsrtXform, p0, p1, p2, p3 [3]float64, uScale, vScale float64) {
	w0 := xf.pt(p0[0], p0[1], p0[2])
	w1 := xf.pt(p1[0], p1[1], p1[2])
	w2 := xf.pt(p2[0], p2[1], p2[2])
	w3 := xf.pt(p3[0], p3[1], p3[2])
	e1 := [3]float64{w1[0] - w0[0], w1[1] - w0[1], w1[2] - w0[2]}
	e2 := [3]float64{w2[0] - w0[0], w2[1] - w0[1], w2[2] - w0[2]}
	n := mlsrtNormalize(mlsrtCross(e1, e2))
	i0 := m.addVertex(w0, n, 0, 0)
	i1 := m.addVertex(w1, n, uScale, 0)
	i2 := m.addVertex(w2, n, uScale, vScale)
	i3 := m.addVertex(w3, n, 0, vScale)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mlsrtSubmesh) addBox(xf mlsrtXform, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	// +Z front
	m.addQuad(xf, [3]float64{-hx, -hy, hz}, [3]float64{hx, -hy, hz}, [3]float64{hx, hy, hz}, [3]float64{-hx, hy, hz}, sx, sy)
	// -Z back
	m.addQuad(xf, [3]float64{hx, -hy, -hz}, [3]float64{-hx, -hy, -hz}, [3]float64{-hx, hy, -hz}, [3]float64{hx, hy, -hz}, sx, sy)
	// +X right
	m.addQuad(xf, [3]float64{hx, -hy, hz}, [3]float64{hx, -hy, -hz}, [3]float64{hx, hy, -hz}, [3]float64{hx, hy, hz}, sz, sy)
	// -X left
	m.addQuad(xf, [3]float64{-hx, -hy, -hz}, [3]float64{-hx, -hy, hz}, [3]float64{-hx, hy, hz}, [3]float64{-hx, hy, -hz}, sz, sy)
	// +Y top
	m.addQuad(xf, [3]float64{-hx, hy, hz}, [3]float64{hx, hy, hz}, [3]float64{hx, hy, -hz}, [3]float64{-hx, hy, -hz}, sx, sz)
	// -Y bottom
	m.addQuad(xf, [3]float64{-hx, -hy, -hz}, [3]float64{hx, -hy, -hz}, [3]float64{hx, -hy, hz}, [3]float64{-hx, -hy, hz}, sx, sz)
}

// addTaperedBox adds a frustum centered at origin with bottom (bx, bz), top (tx, tz), and height h.
func (m *mlsrtSubmesh) addTaperedBox(xf mlsrtXform, bx, bz, tx, tz, h float64) {
	if h <= 1e-6 {
		return
	}
	hbx, hbz := bx*0.5, bz*0.5
	htx, htz := tx*0.5, tz*0.5
	hy := h * 0.5
	// +Z
	m.addQuad(xf, [3]float64{-hbx, -hy, hbz}, [3]float64{hbx, -hy, hbz}, [3]float64{htx, hy, htz}, [3]float64{-htx, hy, htz}, bx, h)
	// -Z
	m.addQuad(xf, [3]float64{hbx, -hy, -hbz}, [3]float64{-hbx, -hy, -hbz}, [3]float64{-htx, hy, -htz}, [3]float64{htx, hy, -htz}, bx, h)
	// +X
	m.addQuad(xf, [3]float64{hbx, -hy, hbz}, [3]float64{hbx, -hy, -hbz}, [3]float64{htx, hy, -htz}, [3]float64{htx, hy, htz}, bz, h)
	// -X
	m.addQuad(xf, [3]float64{-hbx, -hy, -hbz}, [3]float64{-hbx, -hy, hbz}, [3]float64{-htx, hy, htz}, [3]float64{-htx, hy, -htz}, bz, h)
	// +Y
	m.addQuad(xf, [3]float64{-htx, hy, htz}, [3]float64{htx, hy, htz}, [3]float64{htx, hy, -htz}, [3]float64{-htx, hy, -htz}, tx, tz)
	// -Y
	m.addQuad(xf, [3]float64{-hbx, -hy, -hbz}, [3]float64{hbx, -hy, -hbz}, [3]float64{hbx, -hy, hbz}, [3]float64{-hbx, -hy, hbz}, bx, bz)
}

// addCylinder adds a Y-axis cylinder/frustum centered at origin.
func (m *mlsrtSubmesh) addCylinder(xf mlsrtXform, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if h <= 1e-6 || segs < 3 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	hy := h * 0.5
	slope := (rBot - rTop) / h
	ny := slope
	nr := 1.0
	nLen := math.Sqrt(ny*ny + nr*nr)
	ny /= nLen
	nr /= nLen

	ringStart := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		ln := [3]float64{ca * nr, ny, sa * nr}
		wn := xf.dir(ln[0], ln[1], ln[2])

		pb := xf.pt(ca*rBot, -hy, sa*rBot)
		pt := xf.pt(ca*rTop, hy, sa*rTop)
		m.addVertex(pb, wn, u, 0)
		m.addVertex(pt, wn, u, 1)
	}
	for i := 0; i < segs; i++ {
		b0 := ringStart + uint32(i*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		// Outward CCW when viewed from outside (+X/+Z): (b0, t0, t1), (b0, t1, b1)
		m.indices = append(m.indices, b0, t0, t1, b0, t1, b1)
	}

	if capTop && rTop > 1e-6 {
		nTop := xf.dir(0, 1, 0)
		cIdx := m.addVertex(xf.pt(0, hy, 0), nTop, 0.5, 0.5)
		base := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(xf.pt(ca*rTop, hy, sa*rTop), nTop, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, base+uint32(i+1), base+uint32(i))
		}
	}
	if capBot && rBot > 1e-6 {
		nBot := xf.dir(0, -1, 0)
		cIdx := m.addVertex(xf.pt(0, -hy, 0), nBot, 0.5, 0.5)
		base := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(xf.pt(ca*rBot, -hy, sa*rBot), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, base+uint32(i), base+uint32(i+1))
		}
	}
}

// addCylinderZ adds a Z-axis cylinder/frustum centered at origin.
func (m *mlsrtSubmesh) addCylinderZ(xf mlsrtXform, rBack, rFront, length float64, segs int, capBack, capFront bool) {
	// Rotate +Y to +Z via rotX(pi/2): (0,1,0) -> (0,0,1)
	m.addCylinder(xf.mul(mlsrtRotX(math.Pi*0.5)), rBack, rFront, length, segs, capBack, capFront)
}

// addCylinderX adds an X-axis cylinder/frustum centered at origin.
func (m *mlsrtSubmesh) addCylinderX(xf mlsrtXform, rNegX, rPosX, length float64, segs int, capNeg, capPos bool) {
	// Rotate +Y to +X via rotZ(-pi/2): (0,1,0) -> (1,0,0)
	m.addCylinder(xf.mul(mlsrtRotZ(-math.Pi*0.5)), rNegX, rPosX, length, segs, capNeg, capPos)
}

// addCylinderBetween adds a cylinder spanning from p0 to p1 in xf's local space.
func (m *mlsrtSubmesh) addCylinderBetween(xf mlsrtXform, p0, p1 [3]float64, r0, r1 float64, segs int, capEnds bool) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-6 {
		return
	}
	up := [3]float64{dx / length, dy / length, dz / length}
	ref := [3]float64{0, 0, 1}
	if math.Abs(up[2]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	right := mlsrtNormalize(mlsrtCross(up, ref))
	fwd := mlsrtNormalize(mlsrtCross(right, up))
	local := mlsrtXform{
		pos:   [3]float64{(p0[0] + p1[0]) * 0.5, (p0[1] + p1[1]) * 0.5, (p0[2] + p1[2]) * 0.5},
		right: right,
		up:    up,
		fwd:   fwd,
	}
	m.addCylinder(xf.mul(local), r0, r1, length, segs, capEnds, capEnds)
}

// addRing adds a hollow cylindrical ring along Y centered at origin.
func (m *mlsrtSubmesh) addRing(xf mlsrtXform, outerR, innerR, h float64, segs int) {
	if h <= 1e-6 || segs < 3 || outerR <= innerR+1e-6 {
		return
	}
	hy := h * 0.5
	// Outer wall
	m.addCylinder(xf, outerR, outerR, h, segs, false, false)
	// Inner wall (inward normals)
	ringStart := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		wn := xf.dir(-ca, 0, -sa)
		m.addVertex(xf.pt(ca*innerR, -hy, sa*innerR), wn, u, 0)
		m.addVertex(xf.pt(ca*innerR, hy, sa*innerR), wn, u, 1)
	}
	for i := 0; i < segs; i++ {
		b0 := ringStart + uint32(i*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		m.indices = append(m.indices, b0, t1, t0, b0, b1, t1)
	}
	// Top and bottom annular faces
	nTop := xf.dir(0, 1, 0)
	nBot := xf.dir(0, -1, 0)
	topStart := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(xf.pt(ca*innerR, hy, sa*innerR), nTop, 0.5+0.3*ca, 0.5+0.3*sa)
		m.addVertex(xf.pt(ca*outerR, hy, sa*outerR), nTop, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		a0 := topStart + uint32(i*2)
		b0 := a0 + 1
		a1 := a0 + 2
		b1 := a0 + 3
		m.indices = append(m.indices, a0, a1, b1, a0, b1, b0)
	}
	botStart := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(xf.pt(ca*innerR, -hy, sa*innerR), nBot, 0.5+0.3*ca, 0.5+0.3*sa)
		m.addVertex(xf.pt(ca*outerR, -hy, sa*outerR), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		a0 := botStart + uint32(i*2)
		b0 := a0 + 1
		a1 := a0 + 2
		b1 := a0 + 3
		m.indices = append(m.indices, a0, b1, a1, a0, b0, b1)
	}
}

// addRingZ adds a hollow cylindrical ring along Z centered at origin.
func (m *mlsrtSubmesh) addRingZ(xf mlsrtXform, outerR, innerR, length float64, segs int) {
	m.addRing(xf.mul(mlsrtRotX(math.Pi*0.5)), outerR, innerR, length, segs)
}

// addSphere adds an ellipsoid centered at origin.
func (m *mlsrtSubmesh) addSphere(xf mlsrtXform, rx, ry, rz float64, uSegs, vSegs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || uSegs < 4 || vSegs < 3 {
		return
	}
	base := uint32(len(m.positions))
	for j := 0; j <= vSegs; j++ {
		v := float64(j) / float64(vSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= uSegs; i++ {
			u := float64(i) / float64(uSegs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			lx, ly, lz := rx*sp*ct, ry*cp, rz*sp*st
			ln := [3]float64{sp * ct / rx, cp / ry, sp * st / rz}
			if j == 0 {
				ln = [3]float64{0, 1, 0}
			} else if j == vSegs {
				ln = [3]float64{0, -1, 0}
			}
			m.addVertex(xf.pt(lx, ly, lz), xf.dir(ln[0], ln[1], ln[2]), u, v)
		}
	}
	stride := uint32(uSegs + 1)
	for j := 0; j < vSegs; j++ {
		for i := 0; i < uSegs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + stride
			c := b + 1
			d := a + 1
			m.indices = append(m.indices, a, d, c, a, c, b)
		}
	}
}

// -----------------------------------------------------------------------------
// Shared weapon subsystems (heatsink barrel, focusing crystal, recoil cradle,
// armored power/ammo drum, targeting optic pod)
// -----------------------------------------------------------------------------

// mlsrtAddLaserBarrel builds a complete sci-fi laser barrel along +Z starting at z=0 in barrelXF.
func mlsrtAddLaserBarrel(
	b *mlsrtBuckets,
	barrelXF mlsrtXform,
	length float64,
	radius float64,
	finCount int,
	heavy bool,
	rng *mlsrtRNG,
) {
	// Inner high-energy beam core tube
	b.frame.addCylinderZ(barrelXF.mul(mlsrtTranslate(0, 0, length*0.46)), radius*0.64, radius*0.58, length*0.92, 16, true, true)

	// Rear breech collar
	b.armor.addCylinderZ(barrelXF.mul(mlsrtTranslate(0, 0, length*0.09)), radius*1.32, radius*1.18, length*0.18, 12, true, true)
	b.accent.addRingZ(barrelXF.mul(mlsrtTranslate(0, 0, length*0.16)), radius*1.24, radius*1.05, length*0.035, 12)

	// Finned heatsink barrel shroud (radial cooling fins + longitudinal spines)
	finStart := length * 0.21
	finEnd := length * 0.78
	if finCount < 4 {
		finCount = 4
	}
	finSpan := finEnd - finStart
	finThick := math.Min(finSpan/float64(finCount)*0.42, radius*0.32)
	finOuterR := radius * 1.18
	if heavy {
		finOuterR = radius * 1.28
	}
	for i := 0; i < finCount; i++ {
		t := float64(i) / float64(finCount-1)
		zPos := finStart + t*finSpan
		taper := 1.0 - 0.14*t
		b.heatsink.addRingZ(
			barrelXF.mul(mlsrtTranslate(0, 0, zPos)),
			finOuterR*taper,
			radius*0.60,
			finThick,
			14,
		)
	}

	// Longitudinal radiator tie-rails (4 around the barrel at 45/135/225/315 deg)
	railLen := finSpan + length*0.08
	railZ := (finStart + finEnd) * 0.5
	railW := radius * 0.20
	railH := radius * 0.26
	for k := 0; k < 4; k++ {
		ang := math.Pi*0.25 + float64(k)*math.Pi*0.5
		rDist := radius * 0.96
		rxf := barrelXF.mul(mlsrtTranslate(math.Cos(ang)*rDist, math.Sin(ang)*rDist, railZ)).mul(mlsrtRotZ(ang))
		b.heatsink.addBox(rxf, railH, railW, railLen)
	}

	// Glowing energy capacitor rings embedded between shroud sections
	capRings := 2
	if heavy {
		capRings = 3
	}
	for i := 0; i < capRings; i++ {
		t := (float64(i) + 1.0) / float64(capRings+1)
		zPos := finStart + t*finSpan
		b.capacitor.addRingZ(barrelXF.mul(mlsrtTranslate(0, 0, zPos)), radius*0.86, radius*0.62, radius*0.22, 14)
	}

	// Upper and lower armored barrel shroud rails
	shroudZ := length * 0.44
	shroudLen := length * 0.52
	b.armor.addBox(barrelXF.mul(mlsrtTranslate(0, radius*1.08, shroudZ)), radius*0.72, radius*0.28, shroudLen)
	b.frame.addBox(barrelXF.mul(mlsrtTranslate(0, -radius*1.02, shroudZ)), radius*0.62, radius*0.24, shroudLen*0.92)

	// Muzzle emitter collar & 4-prong armored cage
	muzzleZ := length * 0.87
	b.heatsink.addRingZ(barrelXF.mul(mlsrtTranslate(0, 0, muzzleZ)), radius*1.12, radius*0.66, length*0.14, 14)
	prongLen := length * 0.16
	prongZ := length*0.92 + rng.rangeF(-0.005, 0.005)*length
	for k := 0; k < 4; k++ {
		ang := float64(k) * math.Pi * 0.5
		rDist := radius * 0.94
		pxf := barrelXF.mul(mlsrtTranslate(math.Cos(ang)*rDist, math.Sin(ang)*rDist, prongZ)).mul(mlsrtRotZ(ang))
		b.armor.addBox(pxf, radius*0.28, radius*0.20, prongLen)
	}

	// Recessed focusing crystal aperture (faceted hexagonal prism + glowing convex lens dome)
	crystalZ := length * 0.89
	b.optic.addRingZ(barrelXF.mul(mlsrtTranslate(0, 0, crystalZ)), radius*0.68, radius*0.46, length*0.06, 12)
	b.crystal.addCylinderZ(barrelXF.mul(mlsrtTranslate(0, 0, crystalZ+length*0.02)), radius*0.48, radius*0.36, length*0.06, 6, true, true)
	b.crystal.addSphere(barrelXF.mul(mlsrtTranslate(0, 0, crystalZ+length*0.045)), radius*0.34, radius*0.34, radius*0.22, 12, 8)
}

// mlsrtAddRecoilCradle builds a hydraulic recoil cradle under/around the breech in cradleXF.
func mlsrtAddRecoilCradle(b *mlsrtBuckets, cradleXF mlsrtXform, w, h, d float64, dual bool) {
	// Main U-frame recoil sled
	b.frame.addBox(cradleXF.mul(mlsrtTranslate(0, -h*0.35, 0)), w, h*0.30, d)
	b.armor.addBox(cradleXF.mul(mlsrtTranslate(-w*0.46, 0, -d*0.05)), w*0.12, h*0.85, d*0.82)
	b.armor.addBox(cradleXF.mul(mlsrtTranslate(w*0.46, 0, -d*0.05)), w*0.12, h*0.85, d*0.82)

	// Hydraulic recoil cylinders (outer dark sleeve + inner polished chrome piston rod)
	xOffsets := []float64{-w * 0.30, w * 0.30}
	if dual {
		xOffsets = []float64{-w * 0.36, -w * 0.14, w * 0.14, w * 0.36}
	}
	cylR := math.Min(w, h) * 0.13
	for _, ox := range xOffsets {
		// Outer hydraulic cylinder jacket
		b.frame.addCylinderZ(cradleXF.mul(mlsrtTranslate(ox, -h*0.18, -d*0.14)), cylR, cylR, d*0.56, 12, true, true)
		// Rear endcap collar
		b.accent.addRingZ(cradleXF.mul(mlsrtTranslate(ox, -h*0.18, d*0.14)), cylR*1.16, cylR*0.72, d*0.06, 12)
		// Telescoping chrome piston rod extending forward to front recoil bulkhead
		b.chrome.addCylinderZ(cradleXF.mul(mlsrtTranslate(ox, -h*0.18, d*0.30)), cylR*0.56, cylR*0.56, d*0.38, 12, true, true)
	}
	// Front recoil bulkhead plate
	b.frame.addBox(cradleXF.mul(mlsrtTranslate(0, -h*0.15, d*0.47)), w*0.92, h*0.62, d*0.08)
}

// mlsrtAddPowerDrum builds an armored cylindrical ammo/power capacitor drum with glowing energy cells.
func mlsrtAddPowerDrum(b *mlsrtBuckets, drumXF mlsrtXform, radius, length float64, axisX bool) {
	xf := drumXF
	if axisX {
		xf = drumXF.mul(mlsrtRotZ(-math.Pi * 0.5))
	} else {
		xf = drumXF.mul(mlsrtRotX(math.Pi * 0.5))
	}
	// Main armored drum body (along local Y in xf)
	b.drum.addCylinder(xf, radius, radius, length, 16, true, true)
	// End reinforcement caps
	b.armor.addCylinder(xf.mul(mlsrtTranslate(0, length*0.48, 0)), radius*1.08, radius*0.96, length*0.10, 16, true, true)
	b.armor.addCylinder(xf.mul(mlsrtTranslate(0, -length*0.48, 0)), radius*0.96, radius*1.08, length*0.10, 16, true, true)
	// Radial armor ribs
	for _, fy := range []float64{-0.26, 0.0, 0.26} {
		b.frame.addRing(xf.mul(mlsrtTranslate(0, fy*length, 0)), radius*1.10, radius*0.98, length*0.07, 16)
	}
	// Glowing energy capacitor cells inset around the drum circumference
	cellCount := 6
	for i := 0; i < cellCount; i++ {
		ang := float64(i) / float64(cellCount) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		cxf := xf.mul(mlsrtTranslate(ca*radius*0.98, 0, sa*radius*0.98)).mul(mlsrtRotY(-ang))
		b.capacitor.addBox(cxf, radius*0.14, length*0.64, radius*0.24)
	}
	// Latch accent strip
	b.accent.addBox(xf.mul(mlsrtTranslate(0, 0, radius*1.06)), radius*0.30, length*0.80, radius*0.10)
}

// mlsrtAddOpticPod builds a targeting optic camera & laser sensor housing facing +Z.
func mlsrtAddOpticPod(b *mlsrtBuckets, podXF mlsrtXform, w, h, d float64) {
	// Armored shroud hood
	b.optic.addBox(podXF, w, h, d)
	// Sloped upper visor brow
	b.armor.addBox(podXF.mul(mlsrtTranslate(0, h*0.48, d*0.10)), w*1.06, h*0.18, d*1.12)
	// Primary targeting optic bezel & glowing lens
	lensR := math.Min(w, h) * 0.30
	b.frame.addRingZ(podXF.mul(mlsrtTranslate(-w*0.14, 0, d*0.50)), lensR*1.18, lensR*0.86, d*0.16, 14)
	b.sensor.addSphere(podXF.mul(mlsrtTranslate(-w*0.14, 0, d*0.53)), lensR*0.86, lensR*0.86, lensR*0.42, 12, 8)
	// Secondary laser rangefinder lens
	subR := lensR * 0.56
	b.frame.addRingZ(podXF.mul(mlsrtTranslate(w*0.26, h*0.10, d*0.50)), subR*1.20, subR*0.82, d*0.12, 12)
	b.crystal.addSphere(podXF.mul(mlsrtTranslate(w*0.26, h*0.10, d*0.52)), subR*0.80, subR*0.80, subR*0.35, 10, 6)
	// Status indicator LED bar
	b.sensor.addBox(podXF.mul(mlsrtTranslate(w*0.26, -h*0.22, d*0.52)), w*0.22, h*0.12, d*0.06)
}

// -----------------------------------------------------------------------------
// Style 1: Tripod-Mounted Pulse-Laser Sentry Turret ("sentry")
// -----------------------------------------------------------------------------

func mlsrtBuildSentry(b *mlsrtBuckets, opts mlsrtOptions, rng *mlsrtRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	hubR := math.Min(W, D) * 0.16
	tripodH := H * 0.52
	footSpreadR := math.Min(W, D) * 0.48

	// 1. Heavy 3-leg armored tripod base resting on y = 0
	hubXF := mlsrtTranslate(0, tripodH, 0)
	b.frame.addCylinder(hubXF.mul(mlsrtTranslate(0, -H*0.04, 0)), hubR*1.15, hubR*0.95, H*0.10, 6, true, true)
	b.armor.addCylinder(hubXF.mul(mlsrtTranslate(0, H*0.03, 0)), hubR*1.05, hubR*0.88, H*0.06, 12, true, true)

	// Azimuth slewing gear ring
	b.chrome.addRing(hubXF.mul(mlsrtTranslate(0, H*0.075, 0)), hubR*0.92, hubR*0.64, H*0.035, 18)

	// Three splayed legs: two forward-angled (+/-58 deg from +Z) and one rear stabilizer (180 deg)
	legAngles := []float64{mlsrtDegToRad(58), mlsrtDegToRad(-58), math.Pi}
	for idx, ang := range legAngles {
		ca, sa := math.Sin(ang), math.Cos(ang)
		hip := [3]float64{ca * hubR * 0.92, tripodH - H*0.03, sa * hubR * 0.92}
		knee := [3]float64{ca * footSpreadR * 0.56, tripodH * 0.56, sa * footSpreadR * 0.56}
		ankle := [3]float64{ca * footSpreadR, H * 0.045, sa * footSpreadR}

		// Hip clevis bracket
		hipXF := mlsrtTranslate(hip[0], hip[1], hip[2]).mul(mlsrtRotY(ang))
		b.armor.addBox(hipXF, hubR*0.42, H*0.07, hubR*0.52)

		// Upper armored leg strut + lower telescoping chrome shaft
		legR := math.Min(W, D) * 0.042
		b.armor.addCylinderBetween(mlsrtIdentity(), hip, knee, legR*1.25, legR*1.05, 10, true)
		b.chrome.addCylinderBetween(mlsrtIdentity(), knee, ankle, legR*0.72, legR*0.64, 10, true)

		// Knee joint drum
		kneeXF := mlsrtTranslate(knee[0], knee[1], knee[2]).mul(mlsrtRotY(ang))
		b.frame.addCylinderX(kneeXF, legR*1.35, legR*1.35, legR*2.4, 10, true, true)

		// Diagonal hydraulic brace from lower central column to knee
		braceBase := [3]float64{ca * hubR * 0.45, tripodH * 0.42, sa * hubR * 0.45}
		b.frame.addCylinderBetween(mlsrtIdentity(), braceBase, knee, legR*0.48, legR*0.44, 8, true)

		// Wide armored footpad flat on y = 0 with ground anchor spike
		footXF := mlsrtTranslate(ankle[0], H*0.02, ankle[2]).mul(mlsrtRotY(ang))
		b.frame.addTaperedBox(footXF, legR*3.4, legR*4.2, legR*2.2, legR*2.8, H*0.04)
		b.accent.addBox(footXF.mul(mlsrtTranslate(0, H*0.022, legR*0.9)), legR*1.8, H*0.012, legR*0.9)
		if idx == 2 {
			// Rear leg stabilization battery clamp
			b.drum.addBox(footXF.mul(mlsrtTranslate(0, H*0.045, -legR*0.8)), legR*2.4, H*0.04, legR*1.8)
		}
	}

	// Central tripod stabilizer column & power conduit
	b.frame.addCylinder(mlsrtTranslate(0, tripodH*0.64, 0), hubR*0.46, hubR*0.52, tripodH*0.54, 10, true, true)
	b.drum.addCylinder(mlsrtTranslate(0, tripodH*0.36, 0), hubR*0.56, hubR*0.46, H*0.06, 10, true, true)

	// 2. Azimuth rotating turret yoke (-yaw)
	yawXF := mlsrtTranslate(0, tripodH+H*0.10, 0).mul(mlsrtRotY(mlsrtDegToRad(opts.Yaw)))
	yokeW := W * 0.36
	yokeD := D * 0.30
	yokeH := H * 0.16

	// Turret turntable base deck
	b.armor.addTaperedBox(yawXF.mul(mlsrtTranslate(0, yokeH*0.25, 0)), yokeW*1.12, yokeD*1.16, yokeW*0.96, yokeD*0.98, yokeH*0.55)
	// Twin elevation trunnion cheeks
	for _, side := range []float64{-1, 1} {
		cheekXF := yawXF.mul(mlsrtTranslate(side*yokeW*0.46, yokeH*0.85, 0))
		b.armor.addTaperedBox(cheekXF, yokeW*0.16, yokeD*0.72, yokeW*0.12, yokeD*0.46, yokeH*1.05)
		b.chrome.addCylinderX(cheekXF.mul(mlsrtTranslate(side*yokeW*0.09, yokeH*0.28, 0)), yokeH*0.26, yokeH*0.26, yokeW*0.12, 12, true, true)
	}
	// Rear telemetry & servo counterweight pack
	b.frame.addBox(yawXF.mul(mlsrtTranslate(0, yokeH*0.48, -yokeD*0.62)), yokeW*0.78, yokeH*0.62, yokeD*0.38)
	b.sensor.addBox(yawXF.mul(mlsrtTranslate(0, yokeH*0.55, -yokeD*0.82)), yokeW*0.42, yokeH*0.12, yokeD*0.04)
	// Whip antenna mast (seed-varied height)
	antH := H * rng.rangeF(0.16, 0.24)
	b.chrome.addCylinder(yawXF.mul(mlsrtTranslate(yokeW*0.32, yokeH*0.80+antH*0.5, -yokeD*0.66)), W*0.012, W*0.005, antH, 8, true, true)

	// 3. Elevation weapon head (-elev pitches barrel up for positive elev)
	elevPivot := yawXF.mul(mlsrtTranslate(0, yokeH*1.15, 0)).mul(mlsrtRotX(-mlsrtDegToRad(opts.Elev)))

	recW := W * 0.30
	recH := H * 0.22
	recD := D * 0.44

	// Main armored weapon receiver carapace
	b.armor.addTaperedBox(elevPivot.mul(mlsrtTranslate(0, recH*0.12, -recD*0.06)), recW, recD, recW*0.84, recD*0.86, recH)
	// Top tactical rail & cooling louvers (seed-driven count)
	louverCount := 4 + rng.intn(3)
	for i := 0; i < louverCount; i++ {
		t := float64(i)/float64(louverCount-1) - 0.5
		b.heatsink.addBox(elevPivot.mul(mlsrtTranslate(0, recH*0.64, t*recD*0.58-recD*0.06)), recW*0.56, recH*0.09, recD*0.06)
	}
	// Side hazard identification plates
	for _, side := range []float64{-1, 1} {
		b.accent.addBox(elevPivot.mul(mlsrtTranslate(side*recW*0.50, recH*0.12, -recD*0.06)), recW*0.04, recH*0.26, recD*0.42)
	}

	// Hydraulic recoil cradle underneath receiver
	mlsrtAddRecoilCradle(b, elevPivot.mul(mlsrtTranslate(0, -recH*0.42, recD*0.10)), recW*0.92, recH*0.58, recD*0.86, false)

	// Side-mounted armored power/ammo capacitor drum (left side)
	drumR := math.Min(W, H) * 0.115
	drumLen := recD * 0.62
	mlsrtAddPowerDrum(b, elevPivot.mul(mlsrtTranslate(-recW*0.68, -recH*0.02, -recD*0.08)), drumR, drumLen, false)
	// Drum mounting bracket & power feed conduit
	b.frame.addBox(elevPivot.mul(mlsrtTranslate(-recW*0.54, -recH*0.02, -recD*0.08)), recW*0.18, recH*0.36, drumLen*0.55)

	// Right-side targeting optic pod
	mlsrtAddOpticPod(b, elevPivot.mul(mlsrtTranslate(recW*0.58, recH*0.28, recD*0.12)), recW*0.44, recH*0.46, recD*0.44)

	// Main pulse-laser finned heatsink barrel extending forward along +Z
	barrelLen := D * 0.64
	barrelR := math.Min(W, H) * 0.068
	finCount := 9 + rng.intn(4)
	mlsrtAddLaserBarrel(b, elevPivot.mul(mlsrtTranslate(0, recH*0.06, recD*0.34)), barrelLen, barrelR, finCount, false, rng)
}

// -----------------------------------------------------------------------------
// Style 2: Armored Ceiling-Drop Corridor Security Laser Pod ("ceiling")
// -----------------------------------------------------------------------------

func mlsrtBuildCeiling(b *mlsrtBuckets, opts mlsrtOptions, rng *mlsrtRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	mountR := math.Min(W, D) * 0.44

	// Built top-down from ceiling plate at y = H down to hanging pod near y = 0,
	// then grounded cleanly in mlsrtBuildScene while preserving ceiling-drop orientation.
	ceilY := H

	// 1. Heavy octagonal ceiling mounting flange & recessed blast-door collar
	b.armor.addCylinder(mlsrtTranslate(0, ceilY-H*0.04, 0), mountR*1.04, mountR, H*0.08, 8, true, true)
	b.frame.addRing(mlsrtTranslate(0, ceilY-H*0.10, 0), mountR*0.92, mountR*0.58, H*0.06, 8)
	// 8 perimeter anchor bolts
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		bx := math.Cos(ang) * mountR * 0.84
		bz := math.Sin(ang) * mountR * 0.84
		b.chrome.addCylinder(mlsrtTranslate(bx, ceilY-H*0.085, bz), mountR*0.05, mountR*0.05, H*0.04, 6, true, true)
	}

	// 4 articulated armored clamshell drop-bay petals deployed around the upper collar
	petalLen := H * 0.24
	petalW := mountR * 0.64
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		pxf := mlsrtTranslate(0, ceilY-H*0.10, 0).
			mul(mlsrtRotY(ang)).
			mul(mlsrtTranslate(0, 0, mountR*0.66)).
			mul(mlsrtRotX(mlsrtDegToRad(-24))).
			mul(mlsrtTranslate(0, -petalLen*0.48, 0))
		b.armor.addTaperedBox(pxf, petalW*0.76, H*0.05, petalW, H*0.06, petalLen)
		b.accent.addBox(pxf.mul(mlsrtTranslate(0, -petalLen*0.30, H*0.032)), petalW*0.56, petalLen*0.16, H*0.015)
	}

	// 2. Telescoping armored drop column with twin chrome hydraulic deployment pistons
	colH := H * 0.28
	colY := ceilY - H*0.10 - colH*0.5
	b.frame.addCylinder(mlsrtTranslate(0, colY, 0), mountR*0.32, mountR*0.38, colH, 12, true, true)
	for _, side := range []float64{-1, 1} {
		b.chrome.addCylinder(mlsrtTranslate(side*mountR*0.42, colY, 0), mountR*0.07, mountR*0.07, colH*0.95, 10, true, true)
		b.frame.addCylinder(mlsrtTranslate(side*mountR*0.42, ceilY-H*0.15, 0), mountR*0.11, mountR*0.11, colH*0.45, 10, true, true)
	}

	// 3. Azimuth rotating inverted gimbal yoke (-yaw)
	swivelY := ceilY - H*0.38
	yawXF := mlsrtTranslate(0, swivelY, 0).mul(mlsrtRotY(mlsrtDegToRad(opts.Yaw)))
	b.chrome.addRing(yawXF, mountR*0.42, mountR*0.26, H*0.05, 16)
	b.armor.addCylinder(yawXF.mul(mlsrtTranslate(0, -H*0.045, 0)), mountR*0.46, mountR*0.40, H*0.06, 12, true, true)

	// Twin descending U-yoke arms
	yokeW := W * 0.56
	yokeArmH := H * 0.30
	for _, side := range []float64{-1, 1} {
		armXF := yawXF.mul(mlsrtTranslate(side*yokeW*0.48, -H*0.06-yokeArmH*0.5, 0))
		b.armor.addTaperedBox(armXF, yokeW*0.14, D*0.16, yokeW*0.18, D*0.24, yokeArmH)
		// Side elevation servo drum
		b.frame.addCylinderX(armXF.mul(mlsrtTranslate(side*yokeW*0.09, -yokeArmH*0.36, 0)), H*0.08, H*0.08, yokeW*0.10, 12, true, true)
		b.sensor.addSphere(armXF.mul(mlsrtTranslate(side*yokeW*0.14, -yokeArmH*0.36, 0)), H*0.026, H*0.026, H*0.026, 8, 6)
	}

	// 4. Compact armored security laser pod (-elev)
	podPivot := yawXF.mul(mlsrtTranslate(0, -H*0.06-yokeArmH*0.86, 0)).mul(mlsrtRotX(-mlsrtDegToRad(opts.Elev)))

	podW := W * 0.42
	podH := H * 0.24
	podD := D * 0.48

	// Chamfered armored security pod shell
	b.armor.addTaperedBox(podPivot.mul(mlsrtTranslate(0, 0, -podD*0.06)), podW*0.88, podD*0.88, podW, podD, podH)
	b.accent.addBox(podPivot.mul(mlsrtTranslate(0, podH*0.32, -podD*0.06)), podW*1.02, podH*0.16, podD*0.52)

	// Rear compact armored power drum with glowing capacitor cells
	drumR := math.Min(podW, podH) * 0.44
	mlsrtAddPowerDrum(b, podPivot.mul(mlsrtTranslate(0, podH*0.12, -podD*0.56)), drumR, podW*0.76, true)

	// Underslung hydraulic recoil cradle
	mlsrtAddRecoilCradle(b, podPivot.mul(mlsrtTranslate(0, -podH*0.46, podD*0.08)), podW*0.76, podH*0.46, podD*0.76, false)

	// Chin-mounted panoramic targeting optic sensor dome
	opticXF := podPivot.mul(mlsrtTranslate(0, -podH*0.74, podD*0.12))
	mlsrtAddOpticPod(b, opticXF, podW*0.56, podH*0.44, podD*0.42)

	// Compact finned heatsink pulse-laser barrel extending forward
	barrelLen := D * 0.56
	barrelR := math.Min(W, H) * 0.068
	finCount := 7 + rng.intn(4)
	mlsrtAddLaserBarrel(b, podPivot.mul(mlsrtTranslate(0, 0, podD*0.34)), barrelLen, barrelR, finCount, false, rng)
}

// -----------------------------------------------------------------------------
// Style 3: Heavy Orbital Twin-Beam Capacitor Defense Turret ("orbital")
// -----------------------------------------------------------------------------

func mlsrtBuildOrbital(b *mlsrtBuckets, opts mlsrtOptions, rng *mlsrtRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	baseR := math.Min(W, D) * 0.46
	baseH := H * 0.28

	// 1. Massive armored octagonal bastion plinth resting on y = 0
	b.armor.addCylinder(mlsrtTranslate(0, baseH*0.5, 0), baseR, baseR*0.84, baseH, 8, true, true)
	b.frame.addCylinder(mlsrtTranslate(0, baseH*0.08, 0), baseR*1.06, baseR*1.02, baseH*0.16, 8, true, true)

	// 8 heavy buttress ribs & deck anchor lugs around bastion perimeter
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		rxf := mlsrtRotY(ang).mul(mlsrtTranslate(0, baseH*0.42, baseR*0.92))
		b.frame.addTaperedBox(rxf, baseR*0.16, baseR*0.24, baseR*0.10, baseR*0.10, baseH*0.84)
		if i%2 == 0 {
			b.accent.addBox(rxf.mul(mlsrtTranslate(0, -baseH*0.16, baseR*0.11)), baseR*0.12, baseH*0.14, baseR*0.04)
		}
	}

	// Massive toothed azimuth slewing ring gear
	slewY := baseH + H*0.05
	b.chrome.addRing(mlsrtTranslate(0, slewY, 0), baseR*0.74, baseR*0.56, H*0.09, 24)
	b.frame.addRing(mlsrtTranslate(0, slewY+H*0.055, 0), baseR*0.78, baseR*0.64, H*0.03, 16)

	// 2. Azimuth rotating armored turret casemate (-yaw)
	yawXF := mlsrtTranslate(0, slewY+H*0.08, 0).mul(mlsrtRotY(mlsrtDegToRad(opts.Yaw)))

	caseW := W * 0.64
	caseD := D * 0.50
	caseH := H * 0.38

	// Sloped faceted main armor carapace
	b.armor.addTaperedBox(yawXF.mul(mlsrtTranslate(0, caseH*0.48, -caseD*0.06)), caseW, caseD, caseW*0.78, caseD*0.76, caseH*0.94)
	// Side reactive-armor skirt plates
	for _, side := range []float64{-1, 1} {
		skirtXF := yawXF.mul(mlsrtTranslate(side*caseW*0.52, caseH*0.36, -caseD*0.06)).mul(mlsrtRotZ(-side * mlsrtDegToRad(14)))
		b.armor.addBox(skirtXF, caseW*0.08, caseH*0.56, caseD*0.78)
		b.accent.addBox(skirtXF.mul(mlsrtTranslate(side*caseW*0.045, 0, caseD*0.18)), caseW*0.02, caseH*0.20, caseD*0.28)
	}
	// Heavy frontal mantlet cheeks flanking twin-barrel trunnion slot
	for _, side := range []float64{-1, 1} {
		b.armor.addTaperedBox(
			yawXF.mul(mlsrtTranslate(side*caseW*0.38, caseH*0.52, caseD*0.38)),
			caseW*0.22, caseD*0.22, caseW*0.16, caseD*0.14, caseH*0.76,
		)
	}

	// Dual heavy rear armored power/ammo capacitor drums (left & right)
	drumR := math.Min(caseW, caseH) * 0.34
	drumLen := caseD * 0.44
	for _, side := range []float64{-1, 1} {
		mlsrtAddPowerDrum(b, yawXF.mul(mlsrtTranslate(side*caseW*0.42, caseH*0.44, -caseD*0.52)), drumR, drumLen, false)
	}

	// Rear heat-exhaust radiator bank between the twin capacitor drums
	radCount := 5 + rng.intn(3)
	for i := 0; i < radCount; i++ {
		t := float64(i)/float64(radCount-1) - 0.5
		b.heatsink.addBox(yawXF.mul(mlsrtTranslate(0, caseH*0.48+t*caseH*0.52, -caseD*0.58)), caseW*0.34, caseH*0.06, caseD*0.14)
	}

	// Roof fire-control targeting optic cupola & radar sensor mast
	cupolaXF := yawXF.mul(mlsrtTranslate(-caseW*0.18, caseH*1.08, caseD*0.04))
	mlsrtAddOpticPod(b, cupolaXF, caseW*0.30, caseH*0.32, caseD*0.30)
	// Comms / orbital targeting dish mast on right roof
	mastXF := yawXF.mul(mlsrtTranslate(caseW*0.24, caseH*1.12, -caseD*0.14))
	b.frame.addCylinder(mastXF, caseW*0.045, caseW*0.032, caseH*0.42, 10, true, true)
	b.armor.addBox(mastXF.mul(mlsrtTranslate(0, caseH*0.22, 0)), caseW*0.22, caseH*0.14, caseD*0.05)
	b.sensor.addSphere(mastXF.mul(mlsrtTranslate(0, caseH*0.24, caseD*0.04)), caseW*0.035, caseW*0.035, caseW*0.035, 8, 6)

	// 3. Twin-beam heavy elevation cradle (-elev)
	elevPivot := yawXF.mul(mlsrtTranslate(0, caseH*0.58, caseD*0.24)).mul(mlsrtRotX(-mlsrtDegToRad(opts.Elev)))

	cradleW := caseW * 0.62
	cradleH := caseH * 0.54
	cradleD := D * 0.34

	// Armored twin-barrel breech housing & 4-piston hydraulic recoil cradle
	b.armor.addBox(elevPivot.mul(mlsrtTranslate(0, 0, cradleD*0.08)), cradleW*0.92, cradleH*0.72, cradleD*0.72)
	mlsrtAddRecoilCradle(b, elevPivot.mul(mlsrtTranslate(0, -cradleH*0.32, cradleD*0.20)), cradleW, cradleH*0.64, cradleD, true)

	// Twin parallel heavy laser barrels with finned heatsink shrouds & focusing crystal apertures
	barrelSep := cradleW * 0.28
	barrelLen := D * 0.66
	barrelR := math.Min(W, H) * 0.062
	finCount := 12 + rng.intn(4)
	for _, side := range []float64{-1, 1} {
		mlsrtAddLaserBarrel(
			b,
			elevPivot.mul(mlsrtTranslate(side*barrelSep, cradleH*0.06, cradleD*0.36)),
			barrelLen,
			barrelR,
			finCount,
			true,
			rng,
		)
	}

	// Central coaxial bridge truss & glowing synchronization capacitor core linking the twin barrels
	for _, fz := range []float64{0.34, 0.64} {
		zPos := cradleD*0.36 + barrelLen*fz
		b.frame.addBox(elevPivot.mul(mlsrtTranslate(0, cradleH*0.06, zPos)), barrelSep*1.82, barrelR*0.68, barrelLen*0.06)
		b.capacitor.addCylinderZ(elevPivot.mul(mlsrtTranslate(0, cradleH*0.06, zPos)), barrelR*0.42, barrelR*0.42, barrelLen*0.12, 12, true, true)
	}
}

// -----------------------------------------------------------------------------
// Material palettes and scene assembly
// -----------------------------------------------------------------------------

type mlsrtPalette struct {
	armor, frame, heatsink, chrome, drum, accent, optic [3]float32
	armorR, armorM                                      float32
	heatsinkR, heatsinkM                                float32
	crystalCol, capacitorCol, sensorCol                 [3]float32
	crystalEm, capacitorEm, sensorEm                    math3d.Vec3
}

func mlsrtMaterialPalette(preset string, lit bool) mlsrtPalette {
	var p mlsrtPalette
	switch preset {
	case mlsrtMatStealth:
		p.armor = [3]float32{0.12, 0.13, 0.15}
		p.armorR, p.armorM = 0.56, 0.35
		p.frame = [3]float32{0.07, 0.08, 0.09}
		p.heatsink = [3]float32{0.20, 0.22, 0.25}
		p.heatsinkR, p.heatsinkM = 0.36, 0.85
		p.chrome = [3]float32{0.62, 0.65, 0.70}
		p.drum = [3]float32{0.16, 0.17, 0.20}
		p.accent = [3]float32{0.68, 0.14, 0.14}
		p.optic = [3]float32{0.08, 0.09, 0.11}
		p.crystalCol = [3]float32{0.46, 0.28, 0.96}
		p.capacitorCol = [3]float32{0.34, 0.52, 0.98}
		p.sensorCol = [3]float32{0.96, 0.14, 0.16}
		if lit {
			p.crystalEm = math3d.Vec3{X: 1.40, Y: 0.75, Z: 2.90}
			p.capacitorEm = math3d.Vec3{X: 0.75, Y: 1.35, Z: 2.65}
			p.sensorEm = math3d.Vec3{X: 2.60, Y: 0.20, Z: 0.22}
		}
	case mlsrtMatCeramic:
		p.armor = [3]float32{0.84, 0.86, 0.88}
		p.armorR, p.armorM = 0.32, 0.12
		p.frame = [3]float32{0.18, 0.20, 0.23}
		p.heatsink = [3]float32{0.58, 0.61, 0.65}
		p.heatsinkR, p.heatsinkM = 0.28, 0.88
		p.chrome = [3]float32{0.82, 0.85, 0.88}
		p.drum = [3]float32{0.36, 0.39, 0.43}
		p.accent = [3]float32{0.92, 0.42, 0.10}
		p.optic = [3]float32{0.12, 0.14, 0.17}
		p.crystalCol = [3]float32{0.16, 0.88, 0.98}
		p.capacitorCol = [3]float32{0.18, 0.82, 0.96}
		p.sensorCol = [3]float32{0.98, 0.32, 0.10}
		if lit {
			p.crystalEm = math3d.Vec3{X: 0.35, Y: 2.40, Z: 2.90}
			p.capacitorEm = math3d.Vec3{X: 0.28, Y: 1.95, Z: 2.50}
			p.sensorEm = math3d.Vec3{X: 2.50, Y: 0.58, Z: 0.16}
		}
	case mlsrtMatIndustrial:
		p.armor = [3]float32{0.30, 0.36, 0.42}
		p.armorR, p.armorM = 0.48, 0.62
		p.frame = [3]float32{0.14, 0.15, 0.16}
		p.heatsink = [3]float32{0.46, 0.48, 0.50}
		p.heatsinkR, p.heatsinkM = 0.38, 0.84
		p.chrome = [3]float32{0.76, 0.78, 0.80}
		p.drum = [3]float32{0.26, 0.28, 0.25}
		p.accent = [3]float32{0.92, 0.74, 0.10}
		p.optic = [3]float32{0.11, 0.12, 0.13}
		p.crystalCol = [3]float32{0.18, 0.94, 0.48}
		p.capacitorCol = [3]float32{0.16, 0.88, 0.44}
		p.sensorCol = [3]float32{0.98, 0.24, 0.10}
		if lit {
			p.crystalEm = math3d.Vec3{X: 0.30, Y: 2.65, Z: 1.10}
			p.capacitorEm = math3d.Vec3{X: 0.24, Y: 2.15, Z: 0.85}
			p.sensorEm = math3d.Vec3{X: 2.55, Y: 0.42, Z: 0.14}
		}
	case mlsrtMatOrbital:
		p.armor = [3]float32{0.22, 0.26, 0.34}
		p.armorR, p.armorM = 0.34, 0.76
		p.frame = [3]float32{0.11, 0.13, 0.17}
		p.heatsink = [3]float32{0.74, 0.58, 0.24}
		p.heatsinkR, p.heatsinkM = 0.26, 0.92
		p.chrome = [3]float32{0.84, 0.86, 0.90}
		p.drum = [3]float32{0.18, 0.20, 0.25}
		p.accent = [3]float32{0.86, 0.82, 0.72}
		p.optic = [3]float32{0.09, 0.10, 0.14}
		p.crystalCol = [3]float32{0.24, 0.78, 1.00}
		p.capacitorCol = [3]float32{0.22, 0.68, 1.00}
		p.sensorCol = [3]float32{1.00, 0.22, 0.14}
		if lit {
			p.crystalEm = math3d.Vec3{X: 0.48, Y: 2.10, Z: 3.10}
			p.capacitorEm = math3d.Vec3{X: 0.38, Y: 1.65, Z: 2.75}
			p.sensorEm = math3d.Vec3{X: 2.70, Y: 0.34, Z: 0.18}
		}
	default: // military
		p.armor = [3]float32{0.28, 0.31, 0.26}
		p.armorR, p.armorM = 0.50, 0.52
		p.frame = [3]float32{0.13, 0.14, 0.15}
		p.heatsink = [3]float32{0.52, 0.38, 0.26}
		p.heatsinkR, p.heatsinkM = 0.34, 0.86
		p.chrome = [3]float32{0.78, 0.80, 0.82}
		p.drum = [3]float32{0.24, 0.26, 0.22}
		p.accent = [3]float32{0.88, 0.68, 0.14}
		p.optic = [3]float32{0.10, 0.11, 0.12}
		p.crystalCol = [3]float32{0.20, 0.86, 0.98}
		p.capacitorCol = [3]float32{0.16, 0.78, 0.96}
		p.sensorCol = [3]float32{0.96, 0.14, 0.12}
		if lit {
			p.crystalEm = math3d.Vec3{X: 0.36, Y: 2.25, Z: 2.85}
			p.capacitorEm = math3d.Vec3{X: 0.26, Y: 1.80, Z: 2.45}
			p.sensorEm = math3d.Vec3{X: 2.65, Y: 0.22, Z: 0.16}
		}
	}

	if !lit {
		p.crystalCol = [3]float32{0.14, 0.18, 0.22}
		p.capacitorCol = [3]float32{0.16, 0.19, 0.22}
		p.sensorCol = [3]float32{0.12, 0.09, 0.10}
	}
	return p
}

func mlsrtBuildScene(opts mlsrtOptions) (*scenemodel.Built, mlsrtReport, error) {
	b := mlsrtNewBuckets()
	rng := mlsrtNewRNG(opts.Seed)

	switch opts.Style {
	case mlsrtStyleSentry:
		mlsrtBuildSentry(b, opts, rng)
	case mlsrtStyleCeiling:
		mlsrtBuildCeiling(b, opts, rng)
	case mlsrtStyleOrbital:
		mlsrtBuildOrbital(b, opts, rng)
	default:
		return nil, mlsrtReport{}, fmt.Errorf("gen mesh turret: unknown style %q", opts.Style)
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shiftY := float32(minY)
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= shiftY
			}
		}
	}

	pal := mlsrtMaterialPalette(opts.Material, opts.Lit)
	makeMat := func(name string, rgb [3]float32, rough, metal float32, emissive math3d.Vec3) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness: rough,
			Metallic:  metal,
			Emissive:  emissive,
		}
	}

	type mlsrtSpecMat struct {
		mesh *mlsrtSubmesh
		mat  scenemodel.Material
	}
	specs := []mlsrtSpecMat{
		{b.armor, makeMat("turret_armor_plate", pal.armor, pal.armorR, pal.armorM, math3d.Vec3{})},
		{b.frame, makeMat("turret_dark_frame", pal.frame, 0.56, 0.78, math3d.Vec3{})},
		{b.heatsink, makeMat("turret_heatsink_metal", pal.heatsink, pal.heatsinkR, pal.heatsinkM, math3d.Vec3{})},
		{b.chrome, makeMat("turret_hydraulic_chrome", pal.chrome, 0.16, 0.96, math3d.Vec3{})},
		{b.drum, makeMat("turret_power_drum", pal.drum, 0.48, 0.60, math3d.Vec3{})},
		{b.accent, makeMat("turret_hazard_accent", pal.accent, 0.42, 0.24, math3d.Vec3{})},
		{b.optic, makeMat("turret_optic_housing", pal.optic, 0.36, 0.45, math3d.Vec3{})},
		{b.crystal, makeMat("turret_focus_crystal", pal.crystalCol, 0.10, 0.08, pal.crystalEm)},
		{b.capacitor, makeMat("turret_capacitor_glow", pal.capacitorCol, 0.14, 0.10, pal.capacitorEm)},
		{b.sensor, makeMat("turret_targeting_optic", pal.sensorCol, 0.12, 0.06, pal.sensorEm)},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		if s.mat.Emissive.X > 0 || s.mat.Emissive.Y > 0 || s.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.WithArea(s.mesh.positions, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
		matNames = append(matNames, s.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("laser_turret")
	if err := root.AddChild(node); err != nil {
		return nil, mlsrtReport{}, fmt.Errorf("gen mesh turret: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"laser_turret": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "laser_turret",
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

	rep := mlsrtReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Yaw:         opts.Yaw,
		Elev:        opts.Elev,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Material:    opts.Material,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mlsrtCleanVec3(bMin),
		BoundsMax:   mlsrtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlsrtWriteGLB(outPath string, opts mlsrtOptions) (mlsrtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mlsrtReport{}, errors.New("gen mesh turret: output path is required")
	}
	built, rep, err := mlsrtBuildScene(opts)
	if err != nil {
		return mlsrtReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlsrtReport{}, fmt.Errorf("gen mesh turret: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlsrtReport{}, fmt.Errorf("gen mesh turret: mkdir: %w", err)
	}
	if err := mlsrtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlsrtReport{}, fmt.Errorf("gen mesh turret: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mlsrtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshturret-*.tmp")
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

func mlsrtCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
