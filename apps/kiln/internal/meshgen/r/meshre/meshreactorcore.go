package meshre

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
	mrctcStyleWarp    = "warp"
	mrctcStyleTokamak = "tokamak"
	mrctcStyleFission = "fission"

	mrctcMatTitanium   = "titanium"
	mrctcMatIndustrial = "industrial"
	mrctcMatCopper     = "copper"
	mrctcMatCeramic    = "ceramic"
	mrctcMatWeathered  = "weathered"

	mrctcDefaultStyle    = mrctcStyleWarp
	mrctcDefaultMaterial = mrctcMatTitanium
	mrctcDefaultCatwalk  = true
	mrctcDefaultLit      = true
	mrctcDefaultSeed     = int64(1)

	mrctcMinDiameter = 2.0
	mrctcMaxDiameter = 24.0
	mrctcMinHeight   = 2.5
	mrctcMaxHeight   = 32.0
	mrctcMinCoils    = 3
	mrctcMaxCoils    = 16
	mrctcMinPipes    = 2
	mrctcMaxPipes    = 12
)

var MeshreactorcoreCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshreactorcore",
	Summary: "Generate procedural sci-fi warp core, toroidal tokamak fusion chamber, heavy-water fission reactor, and solenoid tokamak, warp, fission, arcane, and compact reactor core GLBs, and starship warp cores: a plasma column, a singularity, a tokamak ring, and quantum, industrial and critical reactors",
	Define:  mrctcDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"warp-column", "column"}, {"singularity", "singularity"}, {"ring-tokamak", "tokamak"}, {"quantum", "quantum"}, {"industrial", "industrial"}, {"critical", "critical"}},
	Command: mwrcCommand,
})

type mrctcOptions struct {
	Style    string
	Diameter float64
	Height   float64
	Coils    int
	Pipes    int
	Catwalk  bool
	Lit      bool
	Material string
	Seed     int64
}

type mrctcReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Diameter    float64    `json:"diameter"`
	Height      float64    `json:"height"`
	Coils       int        `json:"coils"`
	Pipes       int        `json:"pipes"`
	Catwalk     bool       `json:"catwalk"`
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

type mrctcResult struct {
	clikit.Result
	mrctcReport
}

func mrctcValidStyle(s string) bool {
	switch s {
	case mrctcStyleWarp, mrctcStyleTokamak, mrctcStyleFission:
		return true
	default:
		return false
	}
}

func mrctcValidMaterial(s string) bool {
	switch s {
	case mrctcMatTitanium, mrctcMatIndustrial, mrctcMatCopper, mrctcMatCeramic, mrctcMatWeathered:
		return true
	default:
		return false
	}
}

func mrctcResolveDefaults(opts mrctcOptions) mrctcOptions {
	switch opts.Style {
	case mrctcStyleTokamak:
		if opts.Diameter == 0 {
			opts.Diameter = 9.5
		}
		if opts.Height == 0 {
			opts.Height = 6.2
		}
		if opts.Coils == 0 {
			opts.Coils = 10
		}
		if opts.Pipes == 0 {
			opts.Pipes = 6
		}
	case mrctcStyleFission:
		if opts.Diameter == 0 {
			opts.Diameter = 5.4
		}
		if opts.Height == 0 {
			opts.Height = 9.6
		}
		if opts.Coils == 0 {
			opts.Coils = 5
		}
		if opts.Pipes == 0 {
			opts.Pipes = 4
		}
	default: // warp
		if opts.Diameter == 0 {
			opts.Diameter = 4.6
		}
		if opts.Height == 0 {
			opts.Height = 12.0
		}
		if opts.Coils == 0 {
			opts.Coils = 7
		}
		if opts.Pipes == 0 {
			opts.Pipes = 4
		}
	}
	return opts
}

func mrctcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		diameter float64
		height   float64
		coils    int
		pipes    int
		catwalk  bool
		lit      bool
		material string
		seed     int64
		asJSON   bool
		prop     mrctFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrctcDefaultStyle, "reactor core `style`: warp, tokamak, fission, solenoid-tokamak, dilithium-warp, pressure-vessel, arcane, or compact (the last five are a tokamak with a central solenoid, a dilithium warp core, a pressurized fission vessel, an arcane crystal cradle and a boxy outpost power unit, which take -rings, -segments and the color flags, -coils 4 to 32 and -pipes 2 to 16, and default to 3.2 m across and 3.2 m high with 12 coils and 6 pipes); kiln gen mesh reactorroom makes a whole reactor chamber")
	fs.Float64Var(&diameter, "diameter", 0, "overall reactor `diameter` in meters (0 = style default; otherwise in [2.0, 24.0])")
	fs.Float64Var(&height, "height", 0, "overall reactor `height` in meters (0 = style default; otherwise in [2.5, 32.0])")
	fs.IntVar(&coils, "coils", 0, "magnetic containment coil ring `count` (0 = style default; otherwise in [3, 16])")
	fs.IntVar(&pipes, "pipes", 0, "heavy coolant manifold pipe `count` (0 = style default; otherwise in [2, 12])")
	fs.BoolVar(&catwalk, "catwalk", mrctcDefaultCatwalk, "include circular service catwalk with safety railings and access ladder")
	fs.BoolVar(&lit, "lit", mrctcDefaultLit, "enable glowing plasma/Cherenkov energy core and radiation status beacons")
	fs.StringVar(&material, "material", mrctcDefaultMaterial, "material `preset`: titanium, industrial, copper, ceramic, or weathered")
	fs.Int64Var(&seed, "seed", mrctcDefaultSeed, "deterministic PRNG `seed` for conduit, valve, and hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	prop.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh reactorcore takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh reactorcore needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if mrctValidStyle(styleNorm) {
			return mrctRun(a, set, mrctArgs{
				style: styleNorm, diameter: diameter, height: height, coils: coils, pipes: pipes, seed: seed, out: outPath, asJSON: asJSON, flags: prop,
			})
		}
		if !mrctcValidStyle(styleNorm) {
			return clikit.Usagef("-style must be warp, tokamak, fission, solenoid-tokamak, dilithium-warp, pressure-vessel, arcane, or compact, got %q", style)
		}
		for _, name := range mrctOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -style solenoid-tokamak, dilithium-warp, pressure-vessel, arcane, or compact only", name)
			}
		}
		matNorm := strings.ToLower(strings.TrimSpace(material))
		if !mrctcValidMaterial(matNorm) {
			return clikit.Usagef("-material must be titanium, industrial, copper, ceramic, or weathered, got %q", material)
		}
		if math.IsNaN(diameter) || math.IsInf(diameter, 0) || diameter < 0 {
			return clikit.Usagef("-diameter must be finite and >= 0, got %v", diameter)
		}
		if diameter > 0 && (diameter < mrctcMinDiameter || diameter > mrctcMaxDiameter) {
			return clikit.Usagef("-diameter must be 0 or in [%.1f, %.1f], got %v", mrctcMinDiameter, mrctcMaxDiameter, diameter)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height > 0 && (height < mrctcMinHeight || height > mrctcMaxHeight) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mrctcMinHeight, mrctcMaxHeight, height)
		}
		if coils < 0 || (coils > 0 && (coils < mrctcMinCoils || coils > mrctcMaxCoils)) {
			return clikit.Usagef("-coils must be 0 or in [%d, %d], got %d", mrctcMinCoils, mrctcMaxCoils, coils)
		}
		if pipes < 0 || (pipes > 0 && (pipes < mrctcMinPipes || pipes > mrctcMaxPipes)) {
			return clikit.Usagef("-pipes must be 0 or in [%d, %d], got %d", mrctcMinPipes, mrctcMaxPipes, pipes)
		}

		opts := mrctcResolveDefaults(mrctcOptions{
			Style:    styleNorm,
			Diameter: diameter,
			Height:   height,
			Coils:    coils,
			Pipes:    pipes,
			Catwalk:  catwalk,
			Lit:      lit,
			Material: matNorm,
			Seed:     seed,
		})

		rep, err := mrctcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrctcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshreactorcore"},
			mrctcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, diameter=%.2fm, height=%.2fm, coils=%d, pipes=%d, catwalk=%t, lit=%t, material=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Diameter, rep.Height, rep.Coils, rep.Pipes, rep.Catwalk, rep.Lit, rep.Material, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mrctcRNG struct {
	state uint64
}

func mrctcNewRNG(seed int64) *mrctcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrctcRNG{state: s}
}

func (r *mrctcRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mrctcRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mrctcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mrctcTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mrctcIdentity() mrctcTransform {
	return mrctcTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mrctcTranslate(x, y, z float64) mrctcTransform {
	t := mrctcIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mrctcRotX(rad float64) mrctcTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mrctcTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mrctcRotY(rad float64) mrctcTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mrctcTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mrctcRotZ(rad float64) mrctcTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mrctcTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mrctcTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mrctcTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mrctcTransform) then(local mrctcTransform) mrctcTransform {
	return mrctcTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mrctcTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mrctcTransform) normal(x, y, z float64) math3d.Vec3 {
	v := t.vec(x, y, z)
	n := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if n < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := 1.0 / n
	return math3d.Vec3{X: float32(v[0] * inv), Y: float32(v[1] * inv), Z: float32(v[2] * inv)}
}

// -----------------------------------------------------------------------------
// Submesh accumulator & primitive builders
// -----------------------------------------------------------------------------

type mrctcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mrctcBuckets struct {
	hull     *mrctcSubmesh
	steel    *mrctcSubmesh
	coil     *mrctcSubmesh
	pipe     *mrctcSubmesh
	pedestal *mrctcSubmesh
	trim     *mrctcSubmesh
	glass    *mrctcSubmesh
	core     *mrctcSubmesh
	beacon   *mrctcSubmesh
}

func mrctcNewBuckets() *mrctcBuckets {
	return &mrctcBuckets{
		hull:     &mrctcSubmesh{},
		steel:    &mrctcSubmesh{},
		coil:     &mrctcSubmesh{},
		pipe:     &mrctcSubmesh{},
		pedestal: &mrctcSubmesh{},
		trim:     &mrctcSubmesh{},
		glass:    &mrctcSubmesh{},
		core:     &mrctcSubmesh{},
		beacon:   &mrctcSubmesh{},
	}
}

func (b *mrctcBuckets) all() []*mrctcSubmesh {
	return []*mrctcSubmesh{
		b.hull, b.steel, b.coil, b.pipe,
		b.pedestal, b.trim, b.glass, b.core, b.beacon,
	}
}

func (m *mrctcSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func mrctcFaceNormal(p0, p1, p2 math3d.Vec3) math3d.Vec3 {
	ux, uy, uz := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
	vx, vy, vz := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
	nx := uy*vz - uz*vy
	ny := uz*vx - ux*vz
	nz := ux*vy - uy*vx
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := 1.0 / l
	return math3d.Vec3{X: float32(nx * inv), Y: float32(ny * inv), Z: float32(nz * inv)}
}

func (m *mrctcSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, u0, v0, u1, v1 float32) {
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mrctcSubmesh) addQuadAuto(p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	n := mrctcFaceNormal(p0, p1, p2)
	m.addQuad(p0, p1, p2, p3, n, u0, v0, u1, v1)
}

func (m *mrctcSubmesh) addBox(t mrctcTransform, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	uX, uY, uZ := float32(sx), float32(sy), float32(sz)

	// +Z
	m.addQuad(t.point(-hx, -hy, hz), t.point(hx, -hy, hz), t.point(hx, hy, hz), t.point(-hx, hy, hz), t.normal(0, 0, 1), 0, 0, uX, uY)
	// -Z
	m.addQuad(t.point(hx, -hy, -hz), t.point(-hx, -hy, -hz), t.point(-hx, hy, -hz), t.point(hx, hy, -hz), t.normal(0, 0, -1), 0, 0, uX, uY)
	// +X
	m.addQuad(t.point(hx, -hy, hz), t.point(hx, -hy, -hz), t.point(hx, hy, -hz), t.point(hx, hy, hz), t.normal(1, 0, 0), 0, 0, uZ, uY)
	// -X
	m.addQuad(t.point(-hx, -hy, -hz), t.point(-hx, -hy, hz), t.point(-hx, hy, hz), t.point(-hx, hy, -hz), t.normal(-1, 0, 0), 0, 0, uZ, uY)
	// +Y
	m.addQuad(t.point(-hx, hy, hz), t.point(hx, hy, hz), t.point(hx, hy, -hz), t.point(-hx, hy, -hz), t.normal(0, 1, 0), 0, 0, uX, uZ)
	// -Y
	m.addQuad(t.point(-hx, -hy, -hz), t.point(hx, -hy, -hz), t.point(hx, -hy, hz), t.point(-hx, -hy, hz), t.normal(0, -1, 0), 0, 0, uX, uZ)
}

func (m *mrctcSubmesh) addCylinder(t mrctcTransform, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if height <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) || segs < 3 {
		return
	}
	hy := height * 0.5
	dr := rBot - rTop
	slopeLen := math.Sqrt(height*height + dr*dr)
	ny := dr / slopeLen
	nr := height / slopeLen

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := t.point(rBot*c0, -hy, rBot*s0)
		p1 := t.point(rBot*c1, -hy, rBot*s1)
		p2 := t.point(rTop*c1, hy, rTop*s1)
		p3 := t.point(rTop*c0, hy, rTop*s0)

		n0 := t.normal(c0*nr, ny, s0*nr)
		n1 := t.normal(c1*nr, ny, s1*nr)

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		vH := float32(height)

		i0 := m.addVertex(p0, n0, u0, 0)
		i1 := m.addVertex(p1, n1, u1, 0)
		i2 := m.addVertex(p2, n1, u1, vH)
		i3 := m.addVertex(p3, n0, u0, vH)
		m.indices = append(m.indices, i0, i2, i1, i0, i3, i2)
	}

	if capTop && rTop > 1e-6 {
		nTop := t.normal(0, 1, 0)
		center := m.addVertex(t.point(0, hy, 0), nTop, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			m.addVertex(t.point(rTop*c, hy, rTop*s), nTop, float32(0.5+0.5*c), float32(0.5+0.5*s))
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, center, ringStart+uint32(next), ringStart+uint32(i))
		}
	}

	if capBot && rBot > 1e-6 {
		nBot := t.normal(0, -1, 0)
		center := m.addVertex(t.point(0, -hy, 0), nBot, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			m.addVertex(t.point(rBot*c, -hy, rBot*s), nBot, float32(0.5+0.5*c), float32(0.5+0.5*s))
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, center, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func (m *mrctcSubmesh) addCylinderY(x, z, y0, y1, rBot, rTop float64, segs int, capBot, capTop bool) {
	h := y1 - y0
	if h <= 1e-6 {
		return
	}
	m.addCylinder(mrctcTranslate(x, (y0+y1)*0.5, z), rBot, rTop, h, segs, capBot, capTop)
}

func (m *mrctcSubmesh) addAnnularRing(t mrctcTransform, rInner, rOuter, height float64, segs int) {
	if height <= 1e-6 || rOuter <= rInner+1e-6 || segs < 3 {
		return
	}
	hy := height * 0.5
	nTop := t.normal(0, 1, 0)
	nBot := t.normal(0, -1, 0)

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		vH := float32(height)

		// Outer wall
		po0 := t.point(rOuter*c0, -hy, rOuter*s0)
		po1 := t.point(rOuter*c1, -hy, rOuter*s1)
		po2 := t.point(rOuter*c1, hy, rOuter*s1)
		po3 := t.point(rOuter*c0, hy, rOuter*s0)
		no0 := t.normal(c0, 0, s0)
		no1 := t.normal(c1, 0, s1)
		j0 := m.addVertex(po0, no0, u0, 0)
		j1 := m.addVertex(po1, no1, u1, 0)
		j2 := m.addVertex(po2, no1, u1, vH)
		j3 := m.addVertex(po3, no0, u0, vH)
		m.indices = append(m.indices, j0, j2, j1, j0, j3, j2)

		// Inner wall (normals point inward)
		pi0 := t.point(rInner*c0, -hy, rInner*s0)
		pi1 := t.point(rInner*c1, -hy, rInner*s1)
		pi2 := t.point(rInner*c1, hy, rInner*s1)
		pi3 := t.point(rInner*c0, hy, rInner*s0)
		ni0 := t.normal(-c0, 0, -s0)
		ni1 := t.normal(-c1, 0, -s1)
		k0 := m.addVertex(pi0, ni0, u0, 0)
		k1 := m.addVertex(pi1, ni1, u1, 0)
		k2 := m.addVertex(pi2, ni1, u1, vH)
		k3 := m.addVertex(pi3, ni0, u0, vH)
		m.indices = append(m.indices, k0, k1, k2, k0, k2, k3)

		// Top face
		m.addQuad(
			t.point(rOuter*c0, hy, rOuter*s0),
			t.point(rInner*c0, hy, rInner*s0),
			t.point(rInner*c1, hy, rInner*s1),
			t.point(rOuter*c1, hy, rOuter*s1),
			nTop, u0, 0, u1, 1,
		)
		// Bottom face
		m.addQuad(
			t.point(rOuter*c1, -hy, rOuter*s1),
			t.point(rInner*c1, -hy, rInner*s1),
			t.point(rInner*c0, -hy, rInner*s0),
			t.point(rOuter*c0, -hy, rOuter*s0),
			nBot, u0, 0, u1, 1,
		)
	}
}

func (m *mrctcSubmesh) addBeveledRing(t mrctcTransform, rInner, rOuter, height, bevel float64, segs int) {
	if bevel <= 1e-6 || bevel*2.2 >= height || bevel*2.2 >= (rOuter-rInner) {
		m.addAnnularRing(t, rInner, rOuter, height, segs)
		return
	}
	// Core middle band
	midH := height - 2*bevel
	m.addAnnularRing(t, rInner, rOuter, midH, segs)
	// Top and bottom chamfered bands via frustum outer/inner walls + caps
	hy := height * 0.5
	my := midH * 0.5
	rOutB := rOuter - bevel
	rInB := rInner + bevel
	nTop := t.normal(0, 1, 0)
	nBot := t.normal(0, -1, 0)
	invSqrt2 := 1.0 / math.Sqrt2

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		// Top outer bevel
		m.addQuad(
			t.point(rOuter*c0, my, rOuter*s0),
			t.point(rOutB*c0, hy, rOutB*s0),
			t.point(rOutB*c1, hy, rOutB*s1),
			t.point(rOuter*c1, my, rOuter*s1),
			t.normal((c0+c1)*0.5*invSqrt2, invSqrt2, (s0+s1)*0.5*invSqrt2),
			u0, 0, u1, 1,
		)
		// Top inner bevel
		m.addQuad(
			t.point(rInB*c0, hy, rInB*s0),
			t.point(rInner*c0, my, rInner*s0),
			t.point(rInner*c1, my, rInner*s1),
			t.point(rInB*c1, hy, rInB*s1),
			t.normal(-(c0+c1)*0.5*invSqrt2, invSqrt2, -(s0+s1)*0.5*invSqrt2),
			u0, 0, u1, 1,
		)
		// Top flat cap
		m.addQuad(
			t.point(rOutB*c0, hy, rOutB*s0),
			t.point(rInB*c0, hy, rInB*s0),
			t.point(rInB*c1, hy, rInB*s1),
			t.point(rOutB*c1, hy, rOutB*s1),
			nTop, u0, 0, u1, 1,
		)

		// Bottom outer bevel
		m.addQuad(
			t.point(rOutB*c0, -hy, rOutB*s0),
			t.point(rOuter*c0, -my, rOuter*s0),
			t.point(rOuter*c1, -my, rOuter*s1),
			t.point(rOutB*c1, -hy, rOutB*s1),
			t.normal((c0+c1)*0.5*invSqrt2, -invSqrt2, (s0+s1)*0.5*invSqrt2),
			u0, 0, u1, 1,
		)
		// Bottom inner bevel
		m.addQuad(
			t.point(rInner*c0, -my, rInner*s0),
			t.point(rInB*c0, -hy, rInB*s0),
			t.point(rInB*c1, -hy, rInB*s1),
			t.point(rInner*c1, -my, rInner*s1),
			t.normal(-(c0+c1)*0.5*invSqrt2, -invSqrt2, -(s0+s1)*0.5*invSqrt2),
			u0, 0, u1, 1,
		)
		// Bottom flat cap
		m.addQuad(
			t.point(rOutB*c1, -hy, rOutB*s1),
			t.point(rInB*c1, -hy, rInB*s1),
			t.point(rInB*c0, -hy, rInB*s0),
			t.point(rOutB*c0, -hy, rOutB*s0),
			nBot, u0, 0, u1, 1,
		)
	}
}

func (m *mrctcSubmesh) addSphere(t mrctcTransform, rx, ry, rz float64, latSegs, lonSegs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || latSegs < 3 || lonSegs < 4 {
		return
	}
	base := uint32(len(m.positions))
	for lat := 0; lat <= latSegs; lat++ {
		v := float64(lat) / float64(latSegs)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			theta := 2.0 * math.Pi * u
			st, ct := math.Sin(theta), math.Cos(theta)
			px := rx * sp * ct
			py := ry * cp
			pz := rz * sp * st
			nx := sp * ct / rx
			ny := cp / ry
			nz := sp * st / rz
			m.addVertex(t.point(px, py, pz), t.normal(nx, ny, nz), float32(u), float32(v))
		}
	}
	stride := uint32(lonSegs + 1)
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			i0 := base + uint32(lat)*stride + uint32(lon)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if lat > 0 {
				m.indices = append(m.indices, i0, i1, i2)
			}
			if lat < latSegs-1 {
				m.indices = append(m.indices, i1, i3, i2)
			}
		}
	}
}

func (m *mrctcSubmesh) addDome(t mrctcTransform, rx, ry, rz float64, latSegs, lonSegs int, upper bool) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || latSegs < 2 || lonSegs < 4 {
		return
	}
	base := uint32(len(m.positions))
	for lat := 0; lat <= latSegs; lat++ {
		frac := float64(lat) / float64(latSegs)
		var phi float64
		if upper {
			phi = (math.Pi * 0.5) * frac
		} else {
			phi = math.Pi*0.5 + (math.Pi*0.5)*frac
		}
		sp, cp := math.Sin(phi), math.Cos(phi)
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			theta := 2.0 * math.Pi * u
			st, ct := math.Sin(theta), math.Cos(theta)
			px := rx * sp * ct
			py := ry * cp
			pz := rz * sp * st
			nx := sp * ct / rx
			ny := cp / ry
			nz := sp * st / rz
			m.addVertex(t.point(px, py, pz), t.normal(nx, ny, nz), float32(u), float32(frac))
		}
	}
	stride := uint32(lonSegs + 1)
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			i0 := base + uint32(lat)*stride + uint32(lon)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if !(upper && lat == 0) {
				m.indices = append(m.indices, i0, i1, i2)
			}
			if !(!upper && lat == latSegs-1) {
				m.indices = append(m.indices, i1, i3, i2)
			}
		}
	}
}

func (m *mrctcSubmesh) addTorus(t mrctcTransform, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	base := uint32(len(m.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := r * ct
			py := minorR * sp
			pz := r * st
			nx := cp * ct
			ny := sp
			nz := cp * st
			m.addVertex(t.point(px, py, pz), t.normal(nx, ny, nz), float32(u*4), float32(v))
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			m.indices = append(m.indices, i0, i1, i2, i1, i3, i2)
		}
	}
}

func mrctcSegmentTransform(p0, p1 [3]float64) (mrctcTransform, float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 {
		return mrctcIdentity(), 0
	}
	inv := 1.0 / length
	up := [3]float64{dx * inv, dy * inv, dz * inv}
	ref := [3]float64{0, 1, 0}
	if math.Abs(up[1]) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	// right = normalize(cross(up, ref))
	rx := up[1]*ref[2] - up[2]*ref[1]
	ry := up[2]*ref[0] - up[0]*ref[2]
	rz := up[0]*ref[1] - up[1]*ref[0]
	rl := math.Sqrt(rx*rx + ry*ry + rz*rz)
	rx, ry, rz = rx/rl, ry/rl, rz/rl
	// fwd = cross(right, up)
	fx := ry*up[2] - rz*up[1]
	fy := rz*up[0] - rx*up[2]
	fz := rx*up[1] - ry*up[0]
	return mrctcTransform{
		pos:   [3]float64{(p0[0] + p1[0]) * 0.5, (p0[1] + p1[1]) * 0.5, (p0[2] + p1[2]) * 0.5},
		right: [3]float64{rx, ry, rz},
		up:    up,
		fwd:   [3]float64{fx, fy, fz},
	}, length
}

func (m *mrctcSubmesh) addPipeSegment(p0, p1 [3]float64, radius float64, segs int, cap0, cap1 bool) {
	t, length := mrctcSegmentTransform(p0, p1)
	if length <= 1e-6 {
		return
	}
	m.addCylinder(t, radius, radius, length, segs, cap0, cap1)
}

func (m *mrctcSubmesh) addPipePath(pts [][3]float64, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || radius <= 1e-6 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		c0 := capEnds && i == 0
		c1 := capEnds && i == len(pts)-2
		m.addPipeSegment(pts[i], pts[i+1], radius, segs, c0, c1)
		if i > 0 {
			m.addSphere(mrctcTranslate(pts[i][0], pts[i][1], pts[i][2]), radius*1.04, radius*1.04, radius*1.04, 6, segs)
		}
	}
}

// addDCoil sweeps a closed D-shaped toroidal field coil loop in the local XY plane.
func (m *mrctcSubmesh) addDCoil(t mrctcTransform, innerX, outerX, halfH, thickInPlane, thickOutPlane float64) {
	if outerX <= innerX+1e-4 || halfH <= 1e-4 {
		return
	}
	// Construct closed 2D D-profile centerline in XY plane.
	const arcSteps = 14
	const straightSteps = 4
	cx := (innerX + outerX) * 0.5
	rx := (outerX - innerX) * 0.5
	pts := make([][2]float64, 0, arcSteps+straightSteps)
	// Outer D-curve from bottom (-pi/2) to top (+pi/2)
	for i := 0; i <= arcSteps; i++ {
		a := -math.Pi*0.5 + math.Pi*float64(i)/float64(arcSteps)
		// Slightly flattened D-shape curve
		ca := math.Cos(a)
		sa := math.Sin(a)
		x := innerX + (outerX-innerX)*math.Pow(math.Max(0, ca), 0.78)
		y := halfH * sa
		pts = append(pts, [2]float64{x, y})
	}
	// Straight inner leg from top down to bottom
	for i := 1; i < straightSteps; i++ {
		f := float64(i) / float64(straightSteps)
		y := halfH * (1.0 - 2.0*f)
		pts = append(pts, [2]float64{innerX, y})
	}
	_ = cx
	_ = rx

	nPts := len(pts)
	hw := thickInPlane * 0.5
	hd := thickOutPlane * 0.5
	// Cross-section: 4 corners (outward/inward in XY, +/-Z out-of-plane)
	type mrctcRing [4]math3d.Vec3
	rings := make([]mrctcRing, nPts)
	for i := 0; i < nPts; i++ {
		prev := pts[(i-1+nPts)%nPts]
		next := pts[(i+1)%nPts]
		tx := next[0] - prev[0]
		ty := next[1] - prev[1]
		tl := math.Sqrt(tx*tx + ty*ty)
		if tl < 1e-8 {
			tx, ty = 0, 1
		} else {
			tx, ty = tx/tl, ty/tl
		}
		// Outward normal in XY plane for CCW loop (outer curve goes up, inner goes down -> right-hand normal is outward)
		nx, ny := ty, -tx
		p := pts[i]
		rings[i] = mrctcRing{
			t.point(p[0]+nx*hw, p[1]+ny*hw, hd),
			t.point(p[0]-nx*hw, p[1]-ny*hw, hd),
			t.point(p[0]-nx*hw, p[1]-ny*hw, -hd),
			t.point(p[0]+nx*hw, p[1]+ny*hw, -hd),
		}
	}

	for i := 0; i < nPts; i++ {
		r0 := rings[i]
		r1 := rings[(i+1)%nPts]
		u0 := float32(i) / float32(nPts)
		u1 := float32(i+1) / float32(nPts)
		for f := 0; f < 4; f++ {
			fn := (f + 1) % 4
			m.addQuadAuto(r0[f], r0[fn], r1[fn], r1[f], u0, 0, u1, 1)
		}
	}
}

// -----------------------------------------------------------------------------
// Shared reactor sub-assemblies
// -----------------------------------------------------------------------------

func mrctcAddBoltRing(m *mrctcSubmesh, y, ringR, boltR, boltH float64, count int) {
	if count <= 0 || ringR <= 1e-5 {
		return
	}
	for i := 0; i < count; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(count)
		bx := ringR * math.Cos(a)
		bz := ringR * math.Sin(a)
		m.addCylinder(mrctcTranslate(bx, y, bz), boltR, boltR, boltH, 6, true, true)
	}
}

func mrctcAddBoltedFlange(b *mrctcBuckets, y, rInner, rOuter, height float64, boltCount int) {
	t := mrctcTranslate(0, y, 0)
	bevel := math.Min(height*0.18, (rOuter-rInner)*0.18)
	b.steel.addBeveledRing(t, rInner, rOuter, height, bevel, 28)
	b.trim.addAnnularRing(mrctcTranslate(0, y, 0), rOuter-0.015, rOuter+0.025, height*0.24, 28)
	boltRingR := (rInner + rOuter) * 0.52
	boltR := math.Max(0.028, (rOuter-rInner)*0.13)
	boltH := math.Max(0.04, height*0.26)
	mrctcAddBoltRing(b.steel, y+height*0.5+boltH*0.42, boltRingR, boltR, boltH, boltCount)
	mrctcAddBoltRing(b.steel, y-height*0.5-boltH*0.42, boltRingR, boltR, boltH, boltCount)
}

func mrctcAddBeacon(b *mrctcBuckets, x, y, z, scale float64) {
	if scale <= 1e-4 {
		return
	}
	baseR := 0.11 * scale
	baseH := 0.09 * scale
	lensR := 0.085 * scale
	lensH := 0.14 * scale

	b.steel.addCylinderY(x, z, y, y+baseH, baseR, baseR*0.88, 12, true, true)
	b.beacon.addCylinderY(x, z, y+baseH, y+baseH+lensH*0.65, lensR, lensR*0.95, 12, false, false)
	b.beacon.addDome(mrctcTranslate(x, y+baseH+lensH*0.65, z), lensR*0.95, lensH*0.48, lensR*0.95, 6, 12, true)
	// Protective metal guard ring & 4 cage bars
	b.trim.addAnnularRing(mrctcTranslate(x, y+baseH+lensH*0.55, z), lensR*1.04, lensR*1.16, 0.024*scale, 12)
	for i := 0; i < 4; i++ {
		a := math.Pi * 0.5 * float64(i)
		cx := x + math.Cos(a)*lensR*1.10
		cz := z + math.Sin(a)*lensR*1.10
		b.trim.addCylinderY(cx, cz, y+baseH*0.8, y+baseH+lensH*0.92, 0.012*scale, 0.012*scale, 6, true, true)
	}
}

func mrctcAddValve(b *mrctcBuckets, pos [3]float64, radialAngle, pipeR float64) {
	t := mrctcTranslate(pos[0], pos[1], pos[2]).then(mrctcRotY(-radialAngle))
	// Valve collar body
	b.steel.addCylinder(t, pipeR*1.42, pipeR*1.42, pipeR*1.6, 12, true, true)
	// Stem extending radially outward along +X of local frame
	stemLen := pipeR * 1.9
	stemT := t.then(mrctcTranslate(pipeR*1.1+stemLen*0.5, 0, 0)).then(mrctcRotZ(-math.Pi * 0.5))
	b.steel.addCylinder(stemT, pipeR*0.28, pipeR*0.22, stemLen, 8, true, true)
	// Handwheel torus at end of stem
	wheelR := math.Max(0.14, pipeR*1.55)
	wheelT := t.then(mrctcTranslate(pipeR*1.1+stemLen, 0, 0)).then(mrctcRotZ(math.Pi * 0.5))
	b.trim.addTorus(wheelT, wheelR, math.Max(0.018, pipeR*0.18), 16, 8)
	// 4 spokes
	for i := 0; i < 4; i++ {
		a := float64(i) * math.Pi * 0.5
		p0 := wheelT.point3(0, 0, 0)
		p1 := wheelT.point3(wheelR*math.Cos(a), 0, wheelR*math.Sin(a))
		b.trim.addPipeSegment(p0, p1, math.Max(0.014, pipeR*0.13), 6, true, true)
	}
}

func mrctcAddCatwalk(b *mrctcBuckets, innerR, outerR, deckY, supportAttachY, ladderAngle float64, rng *mrctcRNG) {
	if outerR <= innerR+0.25 || deckY < 0.8 {
		return
	}
	deckH := 0.09
	b.steel.addAnnularRing(mrctcTranslate(0, deckY, 0), innerR, outerR, deckH, 36)
	// Hazard kickplate along outer edge
	b.trim.addAnnularRing(mrctcTranslate(0, deckY+deckH*0.5+0.06, 0), outerR-0.035, outerR+0.01, 0.12, 36)
	// Inner safety curb
	b.steel.addAnnularRing(mrctcTranslate(0, deckY+deckH*0.5+0.04, 0), innerR-0.01, innerR+0.04, 0.08, 36)

	// Radial cantilever brackets underneath
	brackets := 12
	for i := 0; i < brackets; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(brackets)
		ca, sa := math.Cos(a), math.Sin(a)
		pIn := [3]float64{(innerR - 0.12) * ca, supportAttachY, (innerR - 0.12) * sa}
		pOut := [3]float64{(outerR - 0.08) * ca, deckY - deckH*0.5, (outerR - 0.08) * sa}
		pTopIn := [3]float64{(innerR - 0.12) * ca, deckY - deckH*0.5, (innerR - 0.12) * sa}
		b.steel.addPipeSegment(pIn, pOut, 0.055, 8, true, true)
		b.steel.addPipeSegment(pTopIn, pOut, 0.045, 8, true, true)
	}

	// Safety railing stanchions & dual horizontal rails (leaving gap around ladderAngle)
	railR := outerR - 0.03
	railH := 1.05
	stanchions := 24
	gapHalfAngle := math.Atan2(0.45, railR)

	angleDiff := func(a, bAng float64) float64 {
		d := math.Mod(a-bAng+math.Pi, 2*math.Pi)
		if d < 0 {
			d += 2 * math.Pi
		}
		return math.Abs(d - math.Pi)
	}

	for i := 0; i < stanchions; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(stanchions)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(stanchions)
		inGap0 := angleDiff(a0, ladderAngle) < gapHalfAngle
		inGap1 := angleDiff(a1, ladderAngle) < gapHalfAngle
		if !inGap0 {
			sx, sz := railR*math.Cos(a0), railR*math.Sin(a0)
			b.steel.addCylinderY(sx, sz, deckY+deckH*0.5, deckY+deckH*0.5+railH, 0.028, 0.028, 8, true, true)
			// Periodic catwalk radiation beacon on every 6th stanchion
			if i%6 == 0 {
				mrctcAddBeacon(b, sx, deckY+deckH*0.5+railH, sz, 0.72)
			}
		}
		if !inGap0 && !inGap1 {
			for _, hFrac := range []float64{0.52, 0.98} {
				ry := deckY + deckH*0.5 + railH*hFrac
				p0 := [3]float64{railR * math.Cos(a0), ry, railR * math.Sin(a0)}
				p1 := [3]float64{railR * math.Cos(a1), ry, railR * math.Sin(a1)}
				b.trim.addPipeSegment(p0, p1, 0.022, 6, true, true)
			}
		}
	}

	// Vertical access ladder at ladderAngle from y=0 to deckY + railH
	ca, sa := math.Cos(ladderAngle), math.Sin(ladderAngle)
	tx, tz := -sa, ca // tangent along circumference
	ladR := outerR + 0.08
	halfW := 0.24
	ladTop := deckY + deckH*0.5 + railH
	for _, side := range []float64{-1, 1} {
		rx := ladR*ca + tx*side*halfW
		rz := ladR*sa + tz*side*halfW
		b.steel.addCylinderY(rx, rz, 0, ladTop, 0.024, 0.024, 8, true, true)
	}
	rungStep := 0.32
	for ry := 0.30; ry < deckY+0.15; ry += rungStep {
		p0 := [3]float64{ladR*ca - tx*halfW, ry, ladR*sa - tz*halfW}
		p1 := [3]float64{ladR*ca + tx*halfW, ry, ladR*sa + tz*halfW}
		b.trim.addPipeSegment(p0, p1, 0.016, 6, true, true)
	}
	// Safety cage hoops if catwalk is tall enough
	if deckY > 2.3 {
		cageR := 0.34
		cageCenterX := (ladR + cageR*0.85) * ca
		cageCenterZ := (ladR + cageR*0.85) * sa
		for cy := 2.0; cy <= deckY+0.6; cy += 0.75 {
			hoopSegs := 10
			for s := 0; s < hoopSegs; s++ {
				a0 := ladderAngle - math.Pi*0.72 + (math.Pi*1.44)*float64(s)/float64(hoopSegs)
				a1 := ladderAngle - math.Pi*0.72 + (math.Pi*1.44)*float64(s+1)/float64(hoopSegs)
				p0 := [3]float64{cageCenterX + cageR*math.Cos(a0), cy, cageCenterZ + cageR*math.Sin(a0)}
				p1 := [3]float64{cageCenterX + cageR*math.Cos(a1), cy, cageCenterZ + cageR*math.Sin(a1)}
				b.steel.addPipeSegment(p0, p1, 0.015, 6, true, true)
			}
		}
	}
	_ = rng
}

// -----------------------------------------------------------------------------
// Style 1: Starship Vertical Warp / Antimatter Core Column
// -----------------------------------------------------------------------------

func mrctcBuildWarp(b *mrctcBuckets, opts mrctcOptions, rng *mrctcRNG) {
	R := opts.Diameter * 0.5
	H := opts.Height

	// Base armored octagonal pedestal & injector sump
	pedH := H * 0.13
	b.pedestal.addCylinderY(0, 0, 0, pedH*0.52, R*1.04, R*0.98, 16, true, true)
	b.pedestal.addCylinderY(0, 0, pedH*0.52, pedH, R*0.90, R*0.82, 16, true, true)
	b.trim.addAnnularRing(mrctcTranslate(0, pedH*0.52, 0), R*0.91, R*1.00, 0.06, 16)

	// 8 radial anchor foot pads around pedestal base
	for i := 0; i < 8; i++ {
		a := 2.0 * math.Pi * float64(i) / 8.0
		ft := mrctcTranslate(R*0.98*math.Cos(a), pedH*0.18, R*0.98*math.Sin(a)).then(mrctcRotY(-a))
		b.steel.addBox(ft, R*0.24, pedH*0.36, R*0.18)
	}

	// Lower & upper bolted flange collars framing the containment column
	colBot := pedH
	colTop := H * 0.85
	colH := colTop - colBot
	midY := (colBot + colTop) * 0.5

	glassR := R * 0.42
	coreR := glassR * 0.56

	mrctcAddBoltedFlange(b, colBot+0.14, glassR*0.92, R*0.76, 0.28, 16)
	mrctcAddBoltedFlange(b, colTop-0.14, glassR*0.92, R*0.76, 0.28, 16)

	// Central translucent containment tube
	b.glass.addCylinderY(0, 0, colBot+0.25, colTop-0.25, glassR, glassR, 28, false, false)

	// Central antimatter reaction chamber bulge & glowing energy core column
	b.core.addCylinderY(0, 0, colBot+0.20, colTop-0.20, coreR, coreR, 24, true, true)
	chamberR := glassR * 1.18
	b.glass.addSphere(mrctcTranslate(0, midY, 0), chamberR, chamberR*0.82, chamberR, 14, 24)
	b.core.addSphere(mrctcTranslate(0, midY, 0), coreR*1.65, coreR*1.35, coreR*1.65, 14, 24)

	// Bolted reaction chamber equatorial clamp rings
	mrctcAddBoltedFlange(b, midY+chamberR*0.68, glassR*0.96, R*0.72, 0.20, 12)
	mrctcAddBoltedFlange(b, midY-chamberR*0.68, glassR*0.96, R*0.72, 0.20, 12)

	// Stacked horizontal magnetic containment coil rings along the column
	coilInnerR := glassR * 1.06
	coilOuterR := R * 0.68
	coilH := math.Min(0.32, (colH*0.58)/float64(opts.Coils))
	for i := 0; i < opts.Coils; i++ {
		frac := float64(i+1) / float64(opts.Coils+1)
		cy := colBot + colH*frac
		// Skip crowding directly over the central reaction bulge equator
		if math.Abs(cy-midY) < chamberR*0.42 {
			continue
		}
		// Outer beveled housing + inner copper magnetic winding band
		b.hull.addBeveledRing(mrctcTranslate(0, cy, 0), coilInnerR*1.04, coilOuterR, coilH, coilH*0.22, 28)
		b.coil.addAnnularRing(mrctcTranslate(0, cy, 0), coilInnerR, coilInnerR*1.12, coilH*0.72, 28)
		if opts.Lit {
			// Glowing magnetic plasma pulse ring inside the coil bore
			b.core.addTorus(mrctcTranslate(0, cy, 0), coreR*1.28, coreR*0.14, 24, 8)
		}
	}

	// 4 heavy vertical structural buttress spine pylons at 90-degree intervals
	pylonR := R * 0.78
	for i := 0; i < 4; i++ {
		a := math.Pi*0.25 + math.Pi*0.5*float64(i)
		ca, sa := math.Cos(a), math.Sin(a)
		pt := mrctcTranslate(pylonR*ca, midY, pylonR*sa).then(mrctcRotY(-a))
		b.hull.addBox(pt, R*0.16, colH+0.15, R*0.14)
		// Diagonal base gusset strut
		p0 := [3]float64{R * 0.94 * ca, pedH * 0.85, R * 0.94 * sa}
		p1 := [3]float64{pylonR * ca, colBot + colH*0.18, pylonR * sa}
		b.steel.addPipeSegment(p0, p1, R*0.045, 8, true, true)
		// Radial stabilizer arms connecting spine to coil collars
		for k := 0; k < 3; k++ {
			sy := colBot + colH*(0.22+0.28*float64(k))
			s0 := [3]float64{coilOuterR * 0.96 * ca, sy, coilOuterR * 0.96 * sa}
			s1 := [3]float64{pylonR * ca, sy, pylonR * sa}
			b.steel.addPipeSegment(s0, s1, R*0.036, 8, true, true)
		}
	}

	// Upper antimatter injector crown & plasma transfer dome
	crownH := H - colTop
	b.hull.addCylinderY(0, 0, colTop, colTop+crownH*0.48, R*0.74, R*0.62, 20, true, true)
	b.hull.addDome(mrctcTranslate(0, colTop+crownH*0.48, 0), R*0.58, crownH*0.38, R*0.58, 8, 20, true)
	b.steel.addCylinderY(0, 0, colTop+crownH*0.80, H-0.18, R*0.18, R*0.14, 14, true, true)
	// Top radiation status beacon on apex + 4 perimeter crown beacons
	mrctcAddBeacon(b, 0, H-0.18, 0, 1.0)
	for i := 0; i < 4; i++ {
		a := math.Pi*0.25 + math.Pi*0.5*float64(i)
		mrctcAddBeacon(b, R*0.58*math.Cos(a), colTop+crownH*0.46, R*0.58*math.Sin(a), 0.75)
	}

	// Heavy coolant manifold pipes routed along the exterior
	pipeR := math.Max(0.08, R*0.055)
	for i := 0; i < opts.Pipes; i++ {
		a := 2.0*math.Pi*float64(i)/float64(opts.Pipes) + rng.rangeF(-0.04, 0.04)
		ca, sa := math.Cos(a), math.Sin(a)
		rOut := R * (0.86 + rng.rangeF(-0.02, 0.03))
		yLow := pedH * (0.68 + rng.rangeF(0.0, 0.14))
		yHigh := colTop + crownH*(0.16+rng.rangeF(0.0, 0.14))
		pts := [][3]float64{
			{R * 0.55 * ca, yLow, R * 0.55 * sa},
			{rOut * ca, yLow, rOut * sa},
			{rOut * ca, yHigh, rOut * sa},
			{R * 0.52 * ca, yHigh, R * 0.52 * sa},
		}
		b.pipe.addPipePath(pts, pipeR, 12, true)
		// Flanged pipe couplings along riser
		for _, fy := range []float64{colBot + colH*0.25, colBot + colH*0.75} {
			b.steel.addCylinderY(rOut*ca, rOut*sa, fy-0.06, fy+0.06, pipeR*1.45, pipeR*1.45, 12, true, true)
		}
		// Inline coolant isolation valve on lower half
		valveY := colBot + colH*(0.36+rng.rangeF(-0.04, 0.06))
		mrctcAddValve(b, [3]float64{rOut * ca, valveY, rOut * sa}, a, pipeR)
	}

	// Circular service catwalk around mid-lower gallery
	if opts.Catwalk {
		deckY := math.Max(1.6, H*0.28)
		ladderAng := math.Pi * 0.5
		mrctcAddCatwalk(b, R*0.86, R*1.36, deckY, deckY-0.75, ladderAng, rng)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Toroidal Tokamak Magnetic Fusion Chamber
// -----------------------------------------------------------------------------

func mrctcBuildTokamak(b *mrctcBuckets, opts mrctcOptions, rng *mrctcRNG) {
	R := opts.Diameter * 0.5
	H := opts.Height

	// Cryostat stepped circular base pedestal
	pedH := H * 0.18
	b.pedestal.addCylinderY(0, 0, 0, pedH*0.55, R*1.02, R*0.98, 32, true, true)
	b.pedestal.addCylinderY(0, 0, pedH*0.55, pedH, R*0.92, R*0.88, 32, true, true)
	b.trim.addAnnularRing(mrctcTranslate(0, pedH*0.55, 0), R*0.92, R*0.99, 0.07, 32)

	// Torus geometry parameters
	torusY := pedH + (H-pedH)*0.48
	majorR := R * 0.52
	minorR := math.Min(R*0.24, (H-pedH)*0.30)

	// Central solenoid column running through the torus center
	solR := math.Max(0.28, majorR-minorR*1.45)
	solTop := H * 0.90
	b.hull.addCylinderY(0, 0, pedH, solTop, solR, solR, 24, true, true)
	// Stacked central solenoid induction rings
	solRings := 6
	for i := 0; i < solRings; i++ {
		sy := pedH + (solTop-pedH)*float64(i+1)/float64(solRings+1)
		b.coil.addAnnularRing(mrctcTranslate(0, sy, 0), solR*0.96, solR*1.16, (solTop-pedH)*0.07, 24)
	}
	mrctcAddBoltedFlange(b, solTop, solR*0.55, solR*1.28, 0.22, 12)
	// Top crown sensor mast & beacon
	b.steel.addCylinderY(0, 0, solTop+0.11, H-0.22, solR*0.35, solR*0.24, 16, true, true)
	mrctcAddBeacon(b, 0, H-0.22, 0, 1.0)

	// Toroidal vacuum vessel shell + inner glowing fusion plasma ring
	// Upper and lower armored vessel rings plus equatorial glass viewing ports
	b.glass.addTorus(mrctcTranslate(0, torusY, 0), majorR, minorR*0.92, 36, 16)
	b.core.addTorus(mrctcTranslate(0, torusY, 0), majorR, minorR*0.54, 36, 14)
	if opts.Lit {
		// Inner helical plasma filament core ring
		b.core.addTorus(mrctcTranslate(0, torusY, 0), majorR, minorR*0.26, 36, 10)
	}
	// Armored upper & lower toroidal blankets framing the glass viewport band
	b.hull.addAnnularRing(mrctcTranslate(0, torusY+minorR*0.80, 0), majorR-minorR*0.62, majorR+minorR*0.62, minorR*0.42, 32)
	b.hull.addAnnularRing(mrctcTranslate(0, torusY-minorR*0.80, 0), majorR-minorR*0.62, majorR+minorR*0.62, minorR*0.42, 32)

	// Toroidal Field (TF) D-shaped magnetic containment coils around the vessel
	dInnerX := solR * 1.05
	dOuterX := majorR + minorR*1.46
	dHalfH := minorR * 1.48
	coilThickIn := math.Max(0.14, minorR*0.26)
	coilThickOut := math.Max(0.16, (2*math.Pi*majorR/float64(opts.Coils))*0.24)
	for i := 0; i < opts.Coils; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(opts.Coils)
		ct := mrctcTranslate(0, torusY, 0).then(mrctcRotY(a))
		// Structural steel D-coil casing
		b.hull.addDCoil(ct, dInnerX, dOuterX, dHalfH, coilThickIn, coilThickOut)
		// Inner copper/superconductor winding collar on the D-coil
		b.coil.addDCoil(ct, dInnerX+coilThickIn*0.45, dOuterX-coilThickIn*0.45, dHalfH-coilThickIn*0.45, coilThickIn*0.45, coilThickOut*1.08)

		// Support pedestal pier under every TF coil
		ca, sa := math.Cos(a), math.Sin(a)
		pierR := majorR + minorR*0.65
		pBot := [3]float64{pierR * ca, pedH * 0.95, pierR * sa}
		pTop := [3]float64{pierR * ca, torusY - dHalfH*0.82, pierR * sa}
		b.steel.addPipeSegment(pBot, pTop, math.Max(0.11, coilThickOut*0.45), 10, true, true)
	}

	// Poloidal Field (PF) horizontal outer containment coil rings above & below equator
	pfR := dOuterX + coilThickIn*0.72
	for _, yOff := range []float64{-dHalfH * 0.62, dHalfH * 0.62} {
		b.coil.addBeveledRing(mrctcTranslate(0, torusY+yOff, 0), pfR-0.16, pfR+0.20, 0.24, 0.05, 36)
		b.steel.addAnnularRing(mrctcTranslate(0, torusY+yOff, 0), pfR+0.18, pfR+0.26, 0.10, 36)
	}

	// Equatorial bolted diagnostic port flanges between coils
	portCount := math.Min(float64(opts.Coils), 6)
	nPorts := int(portCount)
	for i := 0; i < nPorts; i++ {
		a := 2.0*math.Pi*(float64(i)+0.5)/float64(nPorts) + rng.rangeF(-0.02, 0.02)
		ca, sa := math.Cos(a), math.Sin(a)
		p0 := [3]float64{(majorR + minorR*0.85) * ca, torusY, (majorR + minorR*0.85) * sa}
		p1 := [3]float64{(dOuterX + 0.42) * ca, torusY, (dOuterX + 0.42) * sa}
		b.steel.addPipeSegment(p0, p1, minorR*0.24, 12, true, true)
		// Bolted flange cap at end of port
		flT := mrctcTranslate(p1[0], p1[1], p1[2]).then(mrctcRotY(-a)).then(mrctcRotZ(-math.Pi * 0.5))
		b.steel.addBeveledRing(flT, minorR*0.10, minorR*0.36, 0.14, 0.03, 14)
		b.glass.addCylinder(flT, minorR*0.18, minorR*0.18, 0.16, 12, true, true)
		if i%2 == 0 {
			mrctcAddBeacon(b, p1[0], p1[1]+minorR*0.36, p1[2], 0.72)
		}
	}

	// Heavy cryogenic coolant manifold ring & vertical feeder pipes
	pipeR := math.Max(0.085, R*0.032)
	collectR := R * 0.86
	b.pipe.addTorus(mrctcTranslate(0, pedH+pipeR*1.6, 0), collectR, pipeR*1.15, 36, 10)
	for i := 0; i < opts.Pipes; i++ {
		a := 2.0*math.Pi*float64(i)/float64(opts.Pipes) + 0.15 + rng.rangeF(-0.03, 0.03)
		ca, sa := math.Cos(a), math.Sin(a)
		rPipe := collectR + 0.12
		pts := [][3]float64{
			{collectR * ca, pedH + pipeR*1.6, collectR * sa},
			{rPipe * ca, pedH + pipeR*1.6, rPipe * sa},
			{rPipe * ca, torusY + dHalfH*0.85, rPipe * sa},
			{(majorR + minorR*0.3) * ca, torusY + dHalfH*0.85, (majorR + minorR*0.3) * sa},
			{(majorR + minorR*0.3) * ca, torusY + minorR*0.95, (majorR + minorR*0.3) * sa},
		}
		b.pipe.addPipePath(pts, pipeR, 12, true)
		mrctcAddValve(b, [3]float64{rPipe * ca, torusY - dHalfH*0.25, rPipe * sa}, a, pipeR)
	}

	// Circular service catwalk encircling the outer cryostat
	if opts.Catwalk {
		catInner := dOuterX + 0.45
		catOuter := catInner + math.Max(0.95, R*0.24)
		deckY := math.Max(1.4, torusY-minorR*0.45)
		mrctcAddCatwalk(b, catInner, catOuter, deckY, pedH*0.9, 0.0, rng)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Industrial Heavy-Water Fission Pressure Vessel
// -----------------------------------------------------------------------------

func mrctcBuildFission(b *mrctcBuckets, opts mrctcOptions, rng *mrctcRNG) {
	R := opts.Diameter * 0.5
	H := opts.Height

	// Heavy concrete biological shield pedestal plinth
	pedH := H * 0.16
	b.pedestal.addCylinderY(0, 0, 0, pedH*0.60, R*1.04, R*1.00, 12, true, true)
	b.pedestal.addCylinderY(0, 0, pedH*0.60, pedH, R*0.94, R*0.88, 12, true, true)
	b.trim.addAnnularRing(mrctcTranslate(0, pedH*0.60, 0), R*0.94, R*1.02, 0.09, 12)

	// Steel Reactor Pressure Vessel (RPV) body
	vesselR := R * 0.58
	vBot := pedH + vesselR*0.32
	vTop := H * 0.68
	vH := vTop - vBot

	// Hemispherical bottom head resting in pedestal saddle
	b.hull.addDome(mrctcTranslate(0, vBot, 0), vesselR, vesselR*0.48, vesselR, 8, 28, false)
	// Lower solid barrel
	winBot := vBot + vH*0.26
	winTop := vBot + vH*0.58
	b.hull.addCylinderY(0, 0, vBot, winBot, vesselR, vesselR, 28, false, false)
	// Upper solid barrel
	b.hull.addCylinderY(0, 0, winTop, vTop, vesselR, vesselR, 28, false, false)

	// Heavy-water Cherenkov observation window band & internal fuel rod assembly cluster
	b.glass.addCylinderY(0, 0, winBot, winTop, vesselR*0.97, vesselR*0.97, 28, false, false)
	// Vertical viewport mullion bars around the Cherenkov window
	for i := 0; i < 8; i++ {
		a := 2.0 * math.Pi * float64(i) / 8.0
		mt := mrctcTranslate(vesselR*0.99*math.Cos(a), (winBot+winTop)*0.5, vesselR*0.99*math.Sin(a)).then(mrctcRotY(-a))
		b.steel.addBox(mt, 0.10, winTop-winBot+0.04, 0.12)
	}
	// Glowing Cherenkov core cylinder + vertical nuclear fuel rod cluster inside
	coreR := vesselR * 0.68
	b.core.addCylinderY(0, 0, winBot-0.08, winTop+0.08, coreR*0.72, coreR*0.72, 24, true, true)
	// Ring of fuel assembly rods inside the Cherenkov pool
	rodCount := 12
	for i := 0; i < rodCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(rodCount)
		rr := coreR * 0.88
		b.core.addCylinderY(rr*math.Cos(a), rr*math.Sin(a), winBot, winTop, 0.045, 0.045, 8, true, true)
	}

	// Main heavy bolted closure flange collar joining RPV barrel and top dome
	mrctcAddBoltedFlange(b, vTop, vesselR*0.86, vesselR*1.28, 0.36, 20)

	// External bolted cooling/shielding collar rings along the barrel
	for i := 0; i < opts.Coils; i++ {
		frac := float64(i+1) / float64(opts.Coils+1)
		cy := vBot + vH*frac
		if cy > winBot+0.12 && cy < winTop-0.12 {
			// Place thin reinforced coil/sensor band framing window edges instead of blocking center
			continue
		}
		b.coil.addBeveledRing(mrctcTranslate(0, cy, 0), vesselR*0.99, vesselR*1.12, 0.22, 0.04, 28)
		mrctcAddBoltRing(b.steel, cy+0.12, vesselR*1.07, 0.025, 0.04, 14)
	}
	// Dedicated heavy bolted collars right at window bottom & top
	mrctcAddBoltedFlange(b, winBot, vesselR*0.94, vesselR*1.14, 0.18, 16)
	mrctcAddBoltedFlange(b, winTop, vesselR*0.94, vesselR*1.14, 0.18, 16)

	// Hemispherical top closure head
	domeH := vesselR * 0.62
	b.hull.addDome(mrctcTranslate(0, vTop+0.16, 0), vesselR, domeH, vesselR, 10, 28, true)

	// Control Rod Drive Mechanism (CRDM) forest rising from the closure head
	crdmTop := H * 0.96
	crdmGrid := [][2]float64{
		{0, 0},
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{0.72, 0.72}, {-0.72, 0.72}, {0.72, -0.72}, {-0.72, -0.72},
	}
	crdmSpacing := vesselR * 0.44
	crdmR := math.Max(0.055, vesselR*0.055)
	for _, g := range crdmGrid {
		gx := g[0] * crdmSpacing
		gz := g[1] * crdmSpacing
		dist := math.Sqrt(gx*gx + gz*gz)
		if dist >= vesselR*0.88 {
			continue
		}
		baseY := vTop + 0.16 + domeH*math.Sqrt(math.Max(0.01, 1.0-(dist/vesselR)*(dist/vesselR))) - 0.08
		b.steel.addCylinderY(gx, gz, baseY, crdmTop, crdmR, crdmR, 10, true, true)
		// Control rod actuator collar & trim cap
		b.coil.addCylinderY(gx, gz, crdmTop-0.36, crdmTop-0.12, crdmR*1.48, crdmR*1.48, 10, true, true)
		b.trim.addCylinderY(gx, gz, crdmTop, crdmTop+0.10, crdmR*1.22, crdmR*0.92, 10, true, true)
	}
	// Seismic restraint plate & lift bridge tying CRDM tubes together
	plateY := crdmTop - 0.55
	b.steel.addAnnularRing(mrctcTranslate(0, plateY, 0), crdmR*1.2, vesselR*0.72, 0.10, 20)
	for i := 0; i < 4; i++ {
		a := math.Pi*0.25 + math.Pi*0.5*float64(i)
		p0 := [3]float64{vesselR * 0.70 * math.Cos(a), plateY, vesselR * 0.70 * math.Sin(a)}
		p1 := [3]float64{vesselR * 0.88 * math.Cos(a), vTop + 0.34, vesselR * 0.88 * math.Sin(a)}
		b.steel.addPipeSegment(p0, p1, 0.048, 8, true, true)
		// Top radiation status beacons on seismic ring perimeter
		mrctcAddBeacon(b, p0[0], plateY+0.05, p0[2], 0.82)
	}

	// Primary coolant loop manifold pipes (hot-leg / cold-leg nozzles + main coolant pump housings)
	pipeR := math.Max(0.11, R*0.068)
	nozzleY := vBot + vH*0.82
	for i := 0; i < opts.Pipes; i++ {
		a := 2.0*math.Pi*float64(i)/float64(opts.Pipes) + rng.rangeF(-0.03, 0.03)
		ca, sa := math.Cos(a), math.Sin(a)
		rLoop := R * (0.94 + rng.rangeF(-0.02, 0.03))
		yLow := pedH * 0.72
		pts := [][3]float64{
			{vesselR * 0.88 * ca, nozzleY, vesselR * 0.88 * sa},
			{rLoop * ca, nozzleY, rLoop * sa},
			{rLoop * ca, yLow, rLoop * sa},
			{vesselR * 0.75 * ca, yLow, vesselR * 0.75 * sa},
		}
		b.pipe.addPipePath(pts, pipeR, 14, true)
		// Nozzle bolted flange collar at vessel entry
		nozT := mrctcTranslate((vesselR+0.12)*ca, nozzleY, (vesselR+0.12)*sa).then(mrctcRotY(-a)).then(mrctcRotZ(-math.Pi * 0.5))
		b.steel.addBeveledRing(nozT, pipeR*0.95, pipeR*1.58, 0.18, 0.035, 14)
		// Main coolant pump motor housing on vertical riser
		pumpY := vBot + vH*0.36
		b.hull.addCylinderY(rLoop*ca, rLoop*sa, pumpY-0.38, pumpY+0.38, pipeR*1.75, pipeR*1.65, 14, true, true)
		b.trim.addAnnularRing(mrctcTranslate(rLoop*ca, pumpY, rLoop*sa), pipeR*1.68, pipeR*1.86, 0.14, 14)
		// Isolation gate valve above pump
		mrctcAddValve(b, [3]float64{rLoop * ca, vBot + vH*0.64, rLoop * sa}, a, pipeR)
	}

	// Circular service catwalk near the main closure flange level
	if opts.Catwalk {
		deckY := math.Max(2.0, vTop-0.85)
		mrctcAddCatwalk(b, vesselR*1.12, R*1.38, deckY, deckY-0.95, math.Pi*0.75, rng)
	}
}

// -----------------------------------------------------------------------------
// Material presets & scene assembly
// -----------------------------------------------------------------------------

type mrctcPalette struct {
	hull      [3]float32
	hullR     float32
	hullM     float32
	steel     [3]float32
	steelR    float32
	steelM    float32
	coil      [3]float32
	coilR     float32
	coilM     float32
	pipe      [3]float32
	pipeR     float32
	pipeM     float32
	pedestal  [3]float32
	pedestalR float32
	pedestalM float32
	trim      [3]float32
	trimR     float32
	trimM     float32
	glass     [3]float32
	coreCol   [3]float32
	coreEm    math3d.Vec3
	beaconCol [3]float32
	beaconEm  math3d.Vec3
}

func mrctcMaterialPalette(style, preset string, lit bool) mrctcPalette {
	p := mrctcPalette{
		hull:      [3]float32{0.24, 0.27, 0.32},
		hullR:     0.38,
		hullM:     0.84,
		steel:     [3]float32{0.46, 0.50, 0.54},
		steelR:    0.34,
		steelM:    0.88,
		coil:      [3]float32{0.76, 0.44, 0.22},
		coilR:     0.28,
		coilM:     0.92,
		pipe:      [3]float32{0.20, 0.24, 0.28},
		pipeR:     0.42,
		pipeM:     0.80,
		pedestal:  [3]float32{0.34, 0.36, 0.38},
		pedestalR: 0.78,
		pedestalM: 0.14,
		trim:      [3]float32{0.86, 0.64, 0.12},
		trimR:     0.36,
		trimM:     0.48,
		glass:     [3]float32{0.66, 0.84, 0.94},
		coreCol:   [3]float32{0.10, 0.18, 0.26},
		beaconCol: [3]float32{0.42, 0.22, 0.08},
	}

	switch preset {
	case mrctcMatIndustrial:
		p.hull = [3]float32{0.34, 0.38, 0.41}
		p.hullR = 0.52
		p.hullM = 0.64
		p.steel = [3]float32{0.42, 0.44, 0.46}
		p.coil = [3]float32{0.68, 0.38, 0.16}
		p.pipe = [3]float32{0.72, 0.54, 0.14}
		p.pipeR = 0.46
		p.pipeM = 0.52
		p.pedestal = [3]float32{0.48, 0.48, 0.46}
		p.pedestalR = 0.88
		p.pedestalM = 0.04
		p.trim = [3]float32{0.92, 0.68, 0.08}
	case mrctcMatCopper:
		p.hull = [3]float32{0.20, 0.19, 0.20}
		p.hullR = 0.44
		p.hullM = 0.82
		p.steel = [3]float32{0.58, 0.48, 0.30}
		p.steelR = 0.32
		p.steelM = 0.88
		p.coil = [3]float32{0.84, 0.46, 0.24}
		p.coilR = 0.24
		p.coilM = 0.95
		p.pipe = [3]float32{0.68, 0.38, 0.22}
		p.pipeR = 0.30
		p.pipeM = 0.90
		p.pedestal = [3]float32{0.28, 0.26, 0.24}
		p.trim = [3]float32{0.84, 0.66, 0.24}
	case mrctcMatCeramic:
		p.hull = [3]float32{0.82, 0.84, 0.86}
		p.hullR = 0.26
		p.hullM = 0.18
		p.steel = [3]float32{0.64, 0.68, 0.72}
		p.steelR = 0.22
		p.steelM = 0.92
		p.coil = [3]float32{0.26, 0.56, 0.78}
		p.coilR = 0.28
		p.coilM = 0.78
		p.pipe = [3]float32{0.24, 0.26, 0.30}
		p.pedestal = [3]float32{0.72, 0.74, 0.76}
		p.pedestalR = 0.42
		p.pedestalM = 0.12
		p.trim = [3]float32{0.16, 0.62, 0.86}
	case mrctcMatWeathered:
		p.hull = [3]float32{0.28, 0.30, 0.26}
		p.hullR = 0.68
		p.hullM = 0.54
		p.steel = [3]float32{0.36, 0.32, 0.28}
		p.steelR = 0.66
		p.steelM = 0.60
		p.coil = [3]float32{0.52, 0.34, 0.24}
		p.coilR = 0.58
		p.coilM = 0.66
		p.pipe = [3]float32{0.42, 0.24, 0.18}
		p.pipeR = 0.72
		p.pipeM = 0.48
		p.pedestal = [3]float32{0.38, 0.37, 0.34}
		p.pedestalR = 0.92
		p.pedestalM = 0.04
		p.trim = [3]float32{0.64, 0.48, 0.16}
	}

	if lit {
		switch style {
		case mrctcStyleTokamak:
			// Intense violet-magenta fusion plasma + amber radiation beacons
			p.coreCol = [3]float32{0.82, 0.36, 1.00}
			p.coreEm = math3d.Vec3{X: 2.35, Y: 0.82, Z: 3.10}
			p.beaconCol = [3]float32{1.00, 0.56, 0.10}
			p.beaconEm = math3d.Vec3{X: 2.60, Y: 1.25, Z: 0.18}
		case mrctcStyleFission:
			// Iconic deep Cherenkov electric-blue glow + amber caution beacons
			p.coreCol = [3]float32{0.14, 0.62, 1.00}
			p.coreEm = math3d.Vec3{X: 0.32, Y: 1.65, Z: 3.40}
			p.beaconCol = [3]float32{1.00, 0.68, 0.08}
			p.beaconEm = math3d.Vec3{X: 2.80, Y: 1.65, Z: 0.16}
		default: // warp
			// Electric cyan antimatter plasma column + red-amber containment beacons
			p.coreCol = [3]float32{0.22, 0.88, 1.00}
			p.coreEm = math3d.Vec3{X: 0.55, Y: 2.45, Z: 3.20}
			p.beaconCol = [3]float32{1.00, 0.24, 0.12}
			p.beaconEm = math3d.Vec3{X: 2.75, Y: 0.45, Z: 0.18}
		}
	}

	return p
}

func mrctcBuildScene(opts mrctcOptions) (*scenemodel.Built, mrctcReport, error) {
	opts = mrctcResolveDefaults(opts)
	b := mrctcNewBuckets()
	rng := mrctcNewRNG(opts.Seed)

	switch opts.Style {
	case mrctcStyleWarp:
		mrctcBuildWarp(b, opts, rng)
	case mrctcStyleTokamak:
		mrctcBuildTokamak(b, opts, rng)
	case mrctcStyleFission:
		mrctcBuildFission(b, opts, rng)
	default:
		return nil, mrctcReport{}, fmt.Errorf("gen mesh reactorcore: unknown style %q", opts.Style)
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

	pal := mrctcMaterialPalette(opts.Style, opts.Material, opts.Lit)
	makeMat := func(name string, rgb [3]float32, alpha, rough, metal float32, emissive math3d.Vec3, alphaMode render3d.AlphaMode) scenemodel.Material {
		return scenemodel.Material{
			Name:        name,
			DoubleSided: name == "reactor_pressure_hull", // seen from both sides
			BaseColor:   math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: alpha},
			Roughness:   rough,
			Metallic:    metal,
			Emissive:    emissive,
			AlphaMode:   alphaMode,
		}
	}

	type mrctcSpecMat struct {
		mesh *mrctcSubmesh
		mat  scenemodel.Material
	}
	specs := []mrctcSpecMat{
		{b.hull, makeMat("reactor_pressure_hull", pal.hull, 1.0, pal.hullR, pal.hullM, math3d.Vec3{}, render3d.AlphaOpaque)},
		{b.steel, makeMat("reactor_structural_steel", pal.steel, 1.0, pal.steelR, pal.steelM, math3d.Vec3{}, render3d.AlphaOpaque)},
		{b.coil, makeMat("reactor_containment_coil", pal.coil, 1.0, pal.coilR, pal.coilM, math3d.Vec3{}, render3d.AlphaOpaque)},
		{b.pipe, makeMat("reactor_coolant_manifold", pal.pipe, 1.0, pal.pipeR, pal.pipeM, math3d.Vec3{}, render3d.AlphaOpaque)},
		{b.pedestal, makeMat("reactor_base_pedestal", pal.pedestal, 1.0, pal.pedestalR, pal.pedestalM, math3d.Vec3{}, render3d.AlphaOpaque)},
		{b.trim, makeMat("reactor_hazard_trim", pal.trim, 1.0, pal.trimR, pal.trimM, math3d.Vec3{}, render3d.AlphaOpaque)},
		{b.glass, makeMat("reactor_containment_glass", pal.glass, 0.34, 0.10, 0.06, math3d.Vec3{}, render3d.AlphaBlend)},
		{b.core, makeMat("reactor_energy_core", pal.coreCol, 1.0, 0.16, 0.04, pal.coreEm, render3d.AlphaOpaque)},
		{b.beacon, makeMat("reactor_status_beacon", pal.beaconCol, 1.0, 0.18, 0.05, pal.beaconEm, render3d.AlphaOpaque)},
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
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
		matNames = append(matNames, s.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("reactor_core")
	if err := root.AddChild(node); err != nil {
		return nil, mrctcReport{}, fmt.Errorf("gen mesh reactorcore: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"reactor_core": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "reactor_core",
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

	rep := mrctcReport{
		Style:       opts.Style,
		Diameter:    opts.Diameter,
		Height:      opts.Height,
		Coils:       opts.Coils,
		Pipes:       opts.Pipes,
		Catwalk:     opts.Catwalk,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Material:    opts.Material,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mrctcCleanVec3(bMin),
		BoundsMax:   mrctcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrctcWriteGLB(outPath string, opts mrctcOptions) (mrctcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrctcReport{}, errors.New("gen mesh reactorcore: output path is required")
	}
	built, rep, err := mrctcBuildScene(opts)
	if err != nil {
		return mrctcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrctcReport{}, fmt.Errorf("gen mesh reactorcore: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrctcReport{}, fmt.Errorf("gen mesh reactorcore: mkdir: %w", err)
	}
	if err := mrctcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrctcReport{}, fmt.Errorf("gen mesh reactorcore: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mrctcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshreactorcore-*.tmp")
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

func mrctcCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
