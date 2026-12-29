package meshga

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
	mgrgdStyleSectional = "sectional"
	mgrgdStyleRollup    = "rollup"
	mgrgdStyleGlazed    = "glazed"

	mgrgdMatDefault    = "default"
	mgrgdMatWhite      = "white"
	mgrgdMatGalvanized = "galvanized"
	mgrgdMatCharcoal   = "charcoal"
	mgrgdMatCedar      = "cedar"
	mgrgdMatFirehouse  = "firehouse"
	mgrgdMatWeathered  = "weathered"

	mgrgdDefaultStyle    = mgrgdStyleSectional
	mgrgdDefaultMaterial = mgrgdMatDefault
	mgrgdDefaultWidth    = 3.6
	mgrgdDefaultDepth    = 0.65
	mgrgdDefaultHeight   = 2.7
	mgrgdDefaultOpen     = 0.0
	mgrgdDefaultLit      = true
	mgrgdDefaultBollards = true
	mgrgdDefaultSeed     = int64(1)

	mgrgdMinWidth  = 2.0
	mgrgdMaxWidth  = 8.0
	mgrgdMinDepth  = 0.30
	mgrgdMaxDepth  = 2.50
	mgrgdMinHeight = 2.0
	mgrgdMaxHeight = 6.0
)

var MeshgaragedoorCommand = &clikit.Command{
	Name:    "meshgaragedoor",
	Summary: "Generate procedural residential sectional, commercial roll-up, and industrial glazed garage door GLBs",
	Define:  mgrgdDefine,
}

type mgrgdOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Open     float64
	Lit      bool
	Bollards bool
	Material string
	Seed     int64
}

type mgrgdReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        float64    `json:"open"`
	Lit         bool       `json:"lit"`
	Bollards    bool       `json:"bollards"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mgrgdResult struct {
	clikit.Result
	mgrgdReport
}

func mgrgdValidStyle(s string) bool {
	switch s {
	case mgrgdStyleSectional, mgrgdStyleRollup, mgrgdStyleGlazed:
		return true
	default:
		return false
	}
}

func mgrgdValidMaterial(m string) bool {
	switch m {
	case mgrgdMatDefault, mgrgdMatWhite, mgrgdMatGalvanized, mgrgdMatCharcoal,
		mgrgdMatCedar, mgrgdMatFirehouse, mgrgdMatWeathered:
		return true
	default:
		return false
	}
}

func mgrgdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		open     float64
		lit      bool
		bollards bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgrgdDefaultStyle, "garage door `style`: sectional, rollup, or glazed")
	fs.Float64Var(&width, "width", mgrgdDefaultWidth, "clear bay `width` in meters (2.0..8.0)")
	fs.Float64Var(&depth, "depth", mgrgdDefaultDepth, "wall surround and housing `depth` in meters (0.30..2.50)")
	fs.Float64Var(&height, "height", mgrgdDefaultHeight, "clear bay `height` in meters (2.0..6.0)")
	fs.Float64Var(&open, "open", mgrgdDefaultOpen, "raised or rolled door opening `fraction` in [0.0, 1.0] (0 = closed, 1 = fully open)")
	fs.BoolVar(&lit, "lit", mgrgdDefaultLit, "enable backlit exterior keypad, photo-eye LEDs, and glowing bay status indicator")
	fs.BoolVar(&bollards, "bollards", mgrgdDefaultBollards, "include yellow steel protective bollard posts flanking the jambs")
	fs.StringVar(&material, "material", mgrgdDefaultMaterial, "surface `material` preset: default, white, galvanized, charcoal, cedar, firehouse, or weathered")
	fs.Int64Var(&seed, "seed", mgrgdDefaultSeed, "deterministic PRNG `seed` for panel, slat, and hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh garagedoor takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh garagedoor needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mgrgdValidStyle(styleNorm) {
			return clikit.Usagef("-style must be sectional, rollup, or glazed, got %q", style)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if !mgrgdValidMaterial(matNorm) {
			return clikit.Usagef("-material must be default, white, galvanized, charcoal, cedar, firehouse, or weathered, got %q", material)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mgrgdMinWidth || width > mgrgdMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mgrgdMinWidth, mgrgdMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mgrgdMinDepth || depth > mgrgdMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.2f, %.2f], got %v", mgrgdMinDepth, mgrgdMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mgrgdMinHeight || height > mgrgdMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mgrgdMinHeight, mgrgdMaxHeight, height)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0.0 || open > 1.0 {
			return clikit.Usagef("-open must be finite and in [0.0, 1.0], got %v", open)
		}

		opts := mgrgdOptions{
			Style:    styleNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Open:     open,
			Lit:      lit,
			Bollards: bollards,
			Material: matNorm,
			Seed:     seed,
		}

		rep, err := mgrgdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrgdResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgaragedoor"},
			mgrgdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, width=%.2f, depth=%.2f, height=%.2f, open=%.2f, lit=%t, bollards=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Bollards, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mgrgdRNG struct {
	state uint64
}

func mgrgdNewRNG(seed int64) *mgrgdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mgrgdRNG{state: s}
}

func (r *mgrgdRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgrgdRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mgrgdRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mgrgdTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mgrgdIdentity() mgrgdTransform {
	return mgrgdTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mgrgdTranslate(x, y, z float64) mgrgdTransform {
	t := mgrgdIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mgrgdRotX(rad float64) mgrgdTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mgrgdTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mgrgdRotY(rad float64) mgrgdTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mgrgdTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mgrgdRotZ(rad float64) mgrgdTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mgrgdTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mgrgdTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mgrgdTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mgrgdTransform) then(local mgrgdTransform) mgrgdTransform {
	return mgrgdTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mgrgdTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mgrgdTransform) normal(x, y, z float64) math3d.Vec3 {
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

type mgrgdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mgrgdBuckets struct {
	doorPanel     *mgrgdSubmesh
	wallJamb      *mgrgdSubmesh
	trackSteel    *mgrgdSubmesh
	glazing       *mgrgdSubmesh
	rubberSeal    *mgrgdSubmesh
	hardware      *mgrgdSubmesh
	bollard       *mgrgdSubmesh
	bollardStripe *mgrgdSubmesh
	indicatorLit  *mgrgdSubmesh
}

func mgrgdNewBuckets() *mgrgdBuckets {
	return &mgrgdBuckets{
		doorPanel:     &mgrgdSubmesh{},
		wallJamb:      &mgrgdSubmesh{},
		trackSteel:    &mgrgdSubmesh{},
		glazing:       &mgrgdSubmesh{},
		rubberSeal:    &mgrgdSubmesh{},
		hardware:      &mgrgdSubmesh{},
		bollard:       &mgrgdSubmesh{},
		bollardStripe: &mgrgdSubmesh{},
		indicatorLit:  &mgrgdSubmesh{},
	}
}

func (b *mgrgdBuckets) all() []*mgrgdSubmesh {
	return []*mgrgdSubmesh{
		b.doorPanel,
		b.wallJamb,
		b.trackSteel,
		b.glazing,
		b.rubberSeal,
		b.hardware,
		b.bollard,
		b.bollardStripe,
		b.indicatorLit,
	}
}

func (m *mgrgdSubmesh) addVertex(pos, norm math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, pos)
	m.normals = append(m.normals, norm)
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (m *mgrgdSubmesh) addQuad(p0, p1, p2, p3, norm math3d.Vec3, uScale, vScale float32) {
	i0 := m.addVertex(p0, norm, 0, 0)
	i1 := m.addVertex(p1, norm, uScale, 0)
	i2 := m.addVertex(p2, norm, uScale, vScale)
	i3 := m.addVertex(p3, norm, 0, vScale)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

// addBox appends an oriented box centered at the origin of xf with dimensions (sx, sy, sz).
func (m *mgrgdSubmesh) addBox(xf mgrgdTransform, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	uX := float32(sx)
	uY := float32(sy)
	uZ := float32(sz)

	// +Z front
	m.addQuad(
		xf.point(-hx, -hy, hz), xf.point(hx, -hy, hz),
		xf.point(hx, hy, hz), xf.point(-hx, hy, hz),
		xf.normal(0, 0, 1), uX, uY,
	)
	// -Z back
	m.addQuad(
		xf.point(hx, -hy, -hz), xf.point(-hx, -hy, -hz),
		xf.point(-hx, hy, -hz), xf.point(hx, hy, -hz),
		xf.normal(0, 0, -1), uX, uY,
	)
	// +X right
	m.addQuad(
		xf.point(hx, -hy, hz), xf.point(hx, -hy, -hz),
		xf.point(hx, hy, -hz), xf.point(hx, hy, hz),
		xf.normal(1, 0, 0), uZ, uY,
	)
	// -X left
	m.addQuad(
		xf.point(-hx, -hy, -hz), xf.point(-hx, -hy, hz),
		xf.point(-hx, hy, hz), xf.point(-hx, hy, -hz),
		xf.normal(-1, 0, 0), uZ, uY,
	)
	// +Y top
	m.addQuad(
		xf.point(-hx, hy, hz), xf.point(hx, hy, hz),
		xf.point(hx, hy, -hz), xf.point(-hx, hy, -hz),
		xf.normal(0, 1, 0), uX, uZ,
	)
	// -Y bottom
	m.addQuad(
		xf.point(-hx, -hy, -hz), xf.point(hx, -hy, -hz),
		xf.point(hx, -hy, hz), xf.point(-hx, -hy, hz),
		xf.normal(0, -1, 0), uX, uZ,
	)
}

// addCylinder appends a Y-axis cylinder centered at the origin of xf.
func (m *mgrgdSubmesh) addCylinder(xf mgrgdTransform, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 || height <= 1e-6 {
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

		p0 := xf.point(rBot*c0, -hy, rBot*s0)
		p1 := xf.point(rBot*c1, -hy, rBot*s1)
		p2 := xf.point(rTop*c1, hy, rTop*s1)
		p3 := xf.point(rTop*c0, hy, rTop*s0)

		n0 := xf.normal(nr*c0, ny, nr*s0)
		n1 := xf.normal(nr*c1, ny, nr*s1)

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		vH := float32(height)

		i0 := m.addVertex(p0, n0, u0, 0)
		i1 := m.addVertex(p1, n1, u1, 0)
		i2 := m.addVertex(p2, n1, u1, vH)
		i3 := m.addVertex(p3, n0, u0, vH)
		// Reverse order so outward normal faces radially outward.
		m.indices = append(m.indices, i0, i2, i1, i0, i3, i2)
	}

	if capTop && rTop > 1e-6 {
		nTop := xf.normal(0, 1, 0)
		center := m.addVertex(xf.point(0, hy, 0), nTop, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(xf.point(rTop*c, hy, rTop*s), nTop, float32(0.5+0.5*c), float32(0.5+0.5*s))
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, center, ring[next], ring[i])
		}
	}

	if capBot && rBot > 1e-6 {
		nBot := xf.normal(0, -1, 0)
		center := m.addVertex(xf.point(0, -hy, 0), nBot, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(xf.point(rBot*c, -hy, rBot*s), nBot, float32(0.5+0.5*c), float32(0.5+0.5*s))
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, center, ring[i], ring[next])
		}
	}
}

// addHemisphere appends a +Y dome centered at the base plane y=0 of xf.
func (m *mgrgdSubmesh) addHemisphere(xf mgrgdTransform, radius float64, rings, segs int) {
	if radius <= 1e-6 || rings < 2 || segs < 4 {
		return
	}
	for r := 0; r < rings; r++ {
		phi0 := 0.5 * math.Pi * float64(r) / float64(rings)
		phi1 := 0.5 * math.Pi * float64(r+1) / float64(rings)
		y0, rad0 := math.Sin(phi0)*radius, math.Cos(phi0)*radius
		y1, rad1 := math.Sin(phi1)*radius, math.Cos(phi1)*radius
		ny0, nr0 := math.Sin(phi0), math.Cos(phi0)
		ny1, nr1 := math.Sin(phi1), math.Cos(phi1)

		for s := 0; s < segs; s++ {
			a0 := 2.0 * math.Pi * float64(s) / float64(segs)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p0 := xf.point(rad0*c0, y0, rad0*s0)
			p1 := xf.point(rad0*c1, y0, rad0*s1)
			p2 := xf.point(rad1*c1, y1, rad1*s1)
			p3 := xf.point(rad1*c0, y1, rad1*s0)

			n0 := xf.normal(nr0*c0, ny0, nr0*s0)
			n1 := xf.normal(nr0*c1, ny0, nr0*s1)
			n2 := xf.normal(nr1*c1, ny1, nr1*s1)
			n3 := xf.normal(nr1*c0, ny1, nr1*s0)

			u0 := float32(s) / float32(segs)
			u1 := float32(s+1) / float32(segs)
			v0 := float32(r) / float32(rings)
			v1 := float32(r+1) / float32(rings)

			i0 := m.addVertex(p0, n0, u0, v0)
			i1 := m.addVertex(p1, n1, u1, v0)
			i2 := m.addVertex(p2, n2, u1, v1)
			i3 := m.addVertex(p3, n3, u0, v1)
			m.indices = append(m.indices, i0, i2, i1, i0, i3, i2)
		}
	}
}

// -----------------------------------------------------------------------------
// Material palettes
// -----------------------------------------------------------------------------

type mgrgdPalette struct {
	doorPanel     [3]float32
	doorRough     float32
	doorMetal     float32
	wallJamb      [3]float32
	wallRough     float32
	wallMetal     float32
	trackSteel    [3]float32
	trackRough    float32
	trackMetal    float32
	glazing       [3]float32
	rubberSeal    [3]float32
	hardware      [3]float32
	hardwareRough float32
	hardwareMetal float32
	bollard       [3]float32
	bollardStripe [3]float32
	indicatorCol  [3]float32
	indicatorEm   math3d.Vec3
}

func mgrgdBuildPalette(style, matPreset string, openFrac float64, lit bool) mgrgdPalette {
	p := mgrgdPalette{
		doorPanel:     [3]float32{0.86, 0.85, 0.82},
		doorRough:     0.42,
		doorMetal:     0.12,
		wallJamb:      [3]float32{0.44, 0.45, 0.47},
		wallRough:     0.72,
		wallMetal:     0.22,
		trackSteel:    [3]float32{0.62, 0.64, 0.67},
		trackRough:    0.34,
		trackMetal:    0.85,
		glazing:       [3]float32{0.11, 0.16, 0.21},
		rubberSeal:    [3]float32{0.08, 0.08, 0.09},
		hardware:      [3]float32{0.20, 0.21, 0.23},
		hardwareRough: 0.36,
		hardwareMetal: 0.78,
		bollard:       [3]float32{0.92, 0.72, 0.08},
		bollardStripe: [3]float32{0.10, 0.10, 0.11},
	}

	// Style-specific defaults when material preset is "default".
	switch style {
	case mgrgdStyleSectional:
		p.doorPanel = [3]float32{0.90, 0.89, 0.85}
		p.doorRough = 0.44
		p.doorMetal = 0.10
		p.wallJamb = [3]float32{0.78, 0.76, 0.72}
		p.wallRough = 0.68
		p.wallMetal = 0.08
	case mgrgdStyleRollup:
		p.doorPanel = [3]float32{0.66, 0.68, 0.71}
		p.doorRough = 0.38
		p.doorMetal = 0.82
		p.wallJamb = [3]float32{0.42, 0.44, 0.46}
		p.wallRough = 0.76
		p.wallMetal = 0.30
	case mgrgdStyleGlazed:
		p.doorPanel = [3]float32{0.22, 0.24, 0.27}
		p.doorRough = 0.32
		p.doorMetal = 0.76
		p.wallJamb = [3]float32{0.58, 0.16, 0.14}
		p.wallRough = 0.48
		p.wallMetal = 0.28
		p.glazing = [3]float32{0.13, 0.19, 0.24}
	}

	// Apply explicit material preset overrides.
	switch matPreset {
	case mgrgdMatWhite:
		p.doorPanel = [3]float32{0.93, 0.93, 0.91}
		p.doorRough = 0.38
		p.doorMetal = 0.12
		p.wallJamb = [3]float32{0.84, 0.84, 0.82}
		p.wallRough = 0.56
		p.wallMetal = 0.10
	case mgrgdMatGalvanized:
		p.doorPanel = [3]float32{0.68, 0.70, 0.73}
		p.doorRough = 0.34
		p.doorMetal = 0.86
		p.wallJamb = [3]float32{0.48, 0.50, 0.53}
		p.wallRough = 0.58
		p.wallMetal = 0.55
	case mgrgdMatCharcoal:
		p.doorPanel = [3]float32{0.16, 0.17, 0.19}
		p.doorRough = 0.36
		p.doorMetal = 0.62
		p.wallJamb = [3]float32{0.26, 0.27, 0.29}
		p.wallRough = 0.55
		p.wallMetal = 0.42
	case mgrgdMatCedar:
		p.doorPanel = [3]float32{0.52, 0.31, 0.17}
		p.doorRough = 0.64
		p.doorMetal = 0.04
		p.wallJamb = [3]float32{0.34, 0.22, 0.14}
		p.wallRough = 0.70
		p.wallMetal = 0.06
		p.hardware = [3]float32{0.14, 0.13, 0.13}
	case mgrgdMatFirehouse:
		p.doorPanel = [3]float32{0.68, 0.13, 0.11}
		p.doorRough = 0.34
		p.doorMetal = 0.45
		p.wallJamb = [3]float32{0.20, 0.21, 0.23}
		p.wallRough = 0.52
		p.wallMetal = 0.45
	case mgrgdMatWeathered:
		p.doorPanel = [3]float32{0.46, 0.43, 0.40}
		p.doorRough = 0.74
		p.doorMetal = 0.48
		p.wallJamb = [3]float32{0.38, 0.35, 0.32}
		p.wallRough = 0.84
		p.wallMetal = 0.25
		p.trackSteel = [3]float32{0.48, 0.45, 0.42}
		p.trackRough = 0.62
	}

	// Status indicator color reflects bay state (green open, amber mid, red closed).
	if lit {
		switch {
		case openFrac >= 0.65:
			p.indicatorCol = [3]float32{0.22, 0.95, 0.45}
			p.indicatorEm = math3d.Vec3{X: 0.25, Y: 1.85, Z: 0.55}
		case openFrac >= 0.15:
			p.indicatorCol = [3]float32{1.00, 0.72, 0.16}
			p.indicatorEm = math3d.Vec3{X: 1.90, Y: 1.20, Z: 0.20}
		default:
			p.indicatorCol = [3]float32{0.96, 0.24, 0.18}
			p.indicatorEm = math3d.Vec3{X: 1.80, Y: 0.28, Z: 0.18}
		}
	} else {
		p.indicatorCol = [3]float32{0.18, 0.19, 0.20}
		p.indicatorEm = math3d.Vec3{}
	}

	return p
}

// -----------------------------------------------------------------------------
// Shared architectural assembly: wall jamb surround, keypad, sensors, bollards
// -----------------------------------------------------------------------------

func mgrgdBuildJambSurround(b *mgrgdBuckets, opts mgrgdOptions, jambW, headerH float64) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	halfW := w * 0.5
	totalW := w + 2.0*jambW
	totalH := h + headerH

	// Left and right structural steel/concrete jamb piers (grounded at y=0).
	for _, side := range []float64{-1, 1} {
		jx := side * (halfW + jambW*0.5)
		b.wallJamb.addBox(mgrgdTranslate(jx, h*0.5, 0), jambW, h, d)
		// Exterior decorative flange reveal trim.
		b.wallJamb.addBox(mgrgdTranslate(jx+side*0.015, totalH*0.5, d*0.5+0.018), jambW*0.85, totalH, 0.036)
		// Perimeter vertical rubber weatherstrip stop on the interior front lip of the jamb.
		b.rubberSeal.addBox(mgrgdTranslate(side*(halfW-0.012), h*0.5, d*0.5-0.055), 0.024, h, 0.028)
		// Anchor base shoe plate at floor level.
		b.trackSteel.addBox(mgrgdTranslate(jx, 0.012, 0), jambW+0.04, 0.024, d+0.04)
	}

	// Overhead steel header lintel spanning across both jambs.
	b.wallJamb.addBox(mgrgdTranslate(0, h+headerH*0.5, 0), totalW, headerH, d)
	// Exterior lintel drip cap flashing along the top front edge.
	b.trackSteel.addBox(mgrgdTranslate(0, totalH+0.018, d*0.5+0.032), totalW+0.06, 0.036, 0.09)
	// Header underside rubber weatherstrip seal.
	b.rubberSeal.addBox(mgrgdTranslate(0, h-0.012, d*0.5-0.055), w, 0.024, 0.028)

	// Flush low-profile steel threshold sill plate across the bay floor (grounded on y=0).
	b.trackSteel.addBox(mgrgdTranslate(0, 0.007, 0), w+0.04, 0.014, d*0.82)
}

func mgrgdBuildKeypadAndIndicators(b *mgrgdBuckets, opts mgrgdOptions, jambW, headerH float64, rng *mgrgdRNG) {
	halfW := opts.Width * 0.5
	frontZ := opts.Depth*0.5 + 0.036

	// Exterior wireless wall keypad on right jamb.
	kpX := halfW + jambW*0.5
	kpY := math.Min(1.38, opts.Height*0.58) + rng.rangeF(-0.02, 0.02)
	kpZ := frontZ + 0.022

	// Keypad housing and hinged weather flip-cover hood.
	b.hardware.addBox(mgrgdTranslate(kpX, kpY, kpZ), 0.088, 0.155, 0.042)
	b.hardware.addBox(mgrgdTranslate(kpX, kpY+0.082, kpZ+0.012), 0.094, 0.018, 0.062)
	// Recessed dark keypad bezel.
	b.rubberSeal.addBox(mgrgdTranslate(kpX, kpY-0.008, kpZ+0.020), 0.068, 0.112, 0.008)

	// 3x4 keypad buttons.
	for row := 0; row < 4; row++ {
		for col := 0; col < 3; col++ {
			bx := kpX + (float64(col)-1.0)*0.018
			by := kpY + 0.018 - float64(row)*0.020
			b.hardware.addBox(mgrgdTranslate(bx, by, kpZ+0.026), 0.011, 0.011, 0.008)
		}
	}

	// Keypad backlight status strip (emissive when -lit=true).
	if opts.Lit {
		b.indicatorLit.addBox(mgrgdTranslate(kpX, kpY+0.048, kpZ+0.024), 0.056, 0.014, 0.006)
	} else {
		b.glazing.addBox(mgrgdTranslate(kpX, kpY+0.048, kpZ+0.024), 0.056, 0.014, 0.006)
	}

	// Infrared safety photo-eye sensors near floor on both interior jamb sides.
	sensorY := 0.16
	sensorZ := opts.Depth*0.5 - 0.12
	for _, side := range []float64{-1, 1} {
		sx := side * (halfW - 0.032)
		b.trackSteel.addBox(mgrgdTranslate(side*(halfW-0.006), sensorY, sensorZ), 0.012, 0.068, 0.052)
		b.rubberSeal.addBox(mgrgdTranslate(sx, sensorY, sensorZ), 0.042, 0.038, 0.034)
		// Lens barrel pointing inward across the bay.
		lensXf := mgrgdTranslate(sx-side*0.024, sensorY, sensorZ).then(mgrgdRotZ(side * math.Pi * 0.5))
		b.hardware.addCylinder(lensXf, 0.010, 0.010, 0.012, 10, true, true)
		if opts.Lit {
			b.indicatorLit.addBox(mgrgdTranslate(sx, sensorY+0.021, sensorZ+0.008), 0.008, 0.008, 0.008)
		}
	}

	// Exterior bay status indicator light mounted above right jamb on the header fascia.
	indX := halfW + jambW*0.5
	indY := opts.Height + headerH*0.52
	indZ := frontZ + 0.038
	// Backplate and protective top visor hood.
	b.hardware.addBox(mgrgdTranslate(indX, indY, frontZ+0.012), 0.135, 0.155, 0.024)
	b.hardware.addBox(mgrgdTranslate(indX, indY+0.068, indZ+0.024), 0.128, 0.016, 0.095)
	// Cylindrical lamp housing.
	lampXf := mgrgdTranslate(indX, indY-0.006, indZ).then(mgrgdRotX(math.Pi * 0.5))
	b.hardware.addCylinder(lampXf, 0.048, 0.048, 0.052, 16, true, true)
	// Glowing lens (emissive when -lit=true, dark glass when -lit=false).
	lensDomeXf := mgrgdTranslate(indX, indY-0.006, indZ+0.024).then(mgrgdRotX(math.Pi * 0.5))
	if opts.Lit {
		b.indicatorLit.addHemisphere(lensDomeXf, 0.040, 6, 16)
	} else {
		b.glazing.addHemisphere(lensDomeXf, 0.040, 6, 16)
	}
}

func mgrgdBuildBollards(b *mgrgdBuckets, opts mgrgdOptions, jambW float64, rng *mgrgdRNG) {
	if !opts.Bollards {
		return
	}
	halfW := opts.Width * 0.5
	bolX := halfW + jambW + 0.22
	bolZ := opts.Depth*0.5 + 0.34
	bolH := 1.02 + rng.rangeF(-0.02, 0.02)
	bolR := 0.082

	for _, side := range []float64{-1, 1} {
		x := side * bolX
		// Heavy bolted square base plate grounded at y=0.
		baseH := 0.022
		b.bollardStripe.addBox(mgrgdTranslate(x, baseH*0.5, bolZ), 0.26, baseH, 0.26)
		// 4 corner anchor bolts.
		for _, bx := range []float64{-0.09, 0.09} {
			for _, bz := range []float64{-0.09, 0.09} {
				b.hardware.addCylinder(mgrgdTranslate(x+bx, baseH+0.009, bolZ+bz), 0.012, 0.012, 0.018, 6, false, true)
			}
		}

		// Main yellow steel bollard shaft.
		shaftH := bolH - baseH - bolR
		shaftY := baseH + shaftH*0.5
		b.bollard.addCylinder(mgrgdTranslate(x, shaftY, bolZ), bolR, bolR, shaftH, 18, false, false)

		// Dual dark hazard collar bands near the top.
		for _, bandY := range []float64{bolH - bolR - 0.12, bolH - bolR - 0.28} {
			b.bollardStripe.addCylinder(mgrgdTranslate(x, bandY, bolZ), bolR+0.004, bolR+0.004, 0.055, 18, true, true)
		}

		// Hemispherical yellow steel dome cap.
		b.bollard.addHemisphere(mgrgdTranslate(x, bolH-bolR, bolZ), bolR, 6, 18)
	}
}

// -----------------------------------------------------------------------------
// Sectional & Glazed track kinematics (vertical -> 90-deg curve -> ceiling)
// -----------------------------------------------------------------------------

// mgrgdTrackPose computes the world center (y, z) and pitch angle around +X for a door
// panel center located at arc-length distance `s` from the floor along the vertical track,
// through a 90-degree radius elbow of radius `curveR`, onto the horizontal ceiling rail.
// At pitch=0 the panel stands vertically (local +Y = world +Y, local +Z = world +Z).
// At pitch=-pi/2 the panel lies horizontally overhead (local +Y points toward -Z, local +Z points down -Y).
func mgrgdTrackPose(s, vertTopY, trackZ, curveR float64) (y, z, pitchX float64) {
	arcLen := 0.5 * math.Pi * curveR
	switch {
	case s <= vertTopY:
		return s, trackZ, 0.0
	case s <= vertTopY+arcLen:
		theta := (s - vertTopY) / curveR // 0 .. pi/2
		y = vertTopY + curveR*math.Sin(theta)
		z = trackZ - curveR*(1.0-math.Cos(theta))
		return y, z, -theta
	default:
		extra := s - (vertTopY + arcLen)
		y = vertTopY + curveR
		z = trackZ - curveR - extra
		return y, z, -0.5 * math.Pi
	}
}

func mgrgdBuildSectionalTracksAndSpring(b *mgrgdBuckets, opts mgrgdOptions, trackZ, curveR, railLen float64, heavyDuty bool) {
	halfW := opts.Width * 0.5
	h := opts.Height
	vertTopY := h - curveR
	ceilY := h

	trackThick := 0.048
	if heavyDuty {
		trackThick = 0.062
	}

	for _, side := range []float64{-1, 1} {
		tx := side * (halfW + trackThick*0.45)

		// Vertical steel C-channel track and wall mounting brackets.
		b.trackSteel.addBox(mgrgdTranslate(tx, vertTopY*0.5, trackZ), trackThick, vertTopY, trackThick)
		numBrack := int(math.Max(3, math.Round(vertTopY/0.75)))
		for i := 0; i < numBrack; i++ {
			by := 0.25 + (vertTopY-0.45)*float64(i)/float64(numBrack-1)
			b.trackSteel.addBox(mgrgdTranslate(tx+side*0.032, by, trackZ+0.025), 0.064, 0.055, 0.045)
		}

		// 90-degree curved elbow segments.
		const arcSegs = 8
		segArc := (0.5 * math.Pi * curveR) / float64(arcSegs)
		for i := 0; i < arcSegs; i++ {
			sMid := vertTopY + (float64(i)+0.5)*segArc
			ey, ez, pitch := mgrgdTrackPose(sMid, vertTopY, trackZ, curveR)
			xf := mgrgdTranslate(tx, ey, ez).then(mgrgdRotX(pitch))
			b.trackSteel.addBox(xf, trackThick, segArc+0.015, trackThick)
		}

		// Horizontal overhead ceiling rail extending toward -Z.
		railStartZ := trackZ - curveR
		railCenterZ := railStartZ - railLen*0.5
		b.trackSteel.addBox(mgrgdTranslate(tx, ceilY, railCenterZ), trackThick, trackThick, railLen)

		// Punched angle-iron ceiling drop hangers at mid and rear of horizontal rail.
		for _, frac := range []float64{0.45, 0.92} {
			hz := railStartZ - railLen*frac
			b.trackSteel.addBox(mgrgdTranslate(tx, ceilY+0.22, hz), 0.032, 0.44, 0.032)
			// Cross-brace gusset.
			braceXf := mgrgdTranslate(tx, ceilY+0.12, hz+0.10).then(mgrgdRotX(math.Pi * 0.25))
			b.trackSteel.addBox(braceXf, 0.024, 0.28, 0.024)
		}
	}

	// Overhead torsion spring shaft mounted above the lintel header.
	shaftY := h + 0.16
	shaftZ := trackZ - 0.04
	shaftLen := opts.Width + 0.34
	shaftXf := mgrgdTranslate(0, shaftY, shaftZ).then(mgrgdRotZ(math.Pi * 0.5))
	b.trackSteel.addCylinder(shaftXf, 0.018, 0.018, shaftLen, 12, true, true)

	// Center bearing plate bracket.
	b.hardware.addBox(mgrgdTranslate(0, shaftY, shaftZ+0.04), 0.09, 0.14, 0.09)

	// Twin wound torsion spring coils flanking the center bracket.
	coilLen := math.Min(0.68, opts.Width*0.22)
	coilR := 0.042
	if heavyDuty {
		coilR = 0.052
	}
	for _, side := range []float64{-1, 1} {
		cx := side * (0.10 + coilLen*0.5)
		coilXf := mgrgdTranslate(cx, shaftY, shaftZ).then(mgrgdRotZ(math.Pi * 0.5))
		b.hardware.addCylinder(coilXf, coilR, coilR, coilLen, 14, true, true)
		// Spring winding cones.
		coneXf := mgrgdTranslate(side*(0.10+coilLen+0.025), shaftY, shaftZ).then(mgrgdRotZ(math.Pi * 0.5))
		b.trackSteel.addCylinder(coneXf, coilR*0.9, coilR*0.65, 0.05, 12, true, true)

		// End cable drums and lift cable down to bottom corner.
		drumX := side * (halfW + 0.07)
		drumXf := mgrgdTranslate(drumX, shaftY, shaftZ).then(mgrgdRotZ(math.Pi * 0.5))
		b.trackSteel.addCylinder(drumXf, 0.072, 0.072, 0.052, 16, true, true)
		// End bearing bracket plate.
		b.trackSteel.addBox(mgrgdTranslate(side*(halfW+0.13), shaftY, shaftZ+0.02), 0.018, 0.15, 0.12)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Residential Paneled Sectional Garage Door with Top Transom Windows
// -----------------------------------------------------------------------------

func mgrgdBuildSectionalDoor(b *mgrgdBuckets, opts mgrgdOptions, rng *mgrgdRNG) {
	jambW := 0.16
	headerH := 0.34
	mgrgdBuildJambSurround(b, opts, jambW, headerH)
	mgrgdBuildKeypadAndIndicators(b, opts, jambW, headerH, rng)
	mgrgdBuildBollards(b, opts, jambW, rng)

	w := opts.Width
	h := opts.Height
	trackZ := opts.Depth*0.5 - 0.11
	curveR := 0.30
	railLen := math.Max(h*0.85, opts.Depth+1.25)

	mgrgdBuildSectionalTracksAndSpring(b, opts, trackZ, curveR, railLen, false)

	// Number of horizontal articulated sections (4 for standard residential, up to 6 for tall bays).
	numSections := int(math.Round(h / 0.58))
	if numSections < 4 {
		numSections = 4
	}
	if numSections > 8 {
		numSections = 8
	}
	secH := h / float64(numSections)
	panelThick := 0.052
	panelW := w - 0.016

	// Number of raised-panel / transom window columns based on width.
	numCols := int(math.Round(w / 0.92))
	if numCols < 2 {
		numCols = 2
	}
	if numCols > 8 {
		numCols = 8
	}

	// Lift travel along the track path when -open in [0, 1].
	liftDist := opts.Open * (h - 0.12)
	vertTopY := h - curveR

	for sec := 0; sec < numSections; sec++ {
		sCenter := liftDist + (float64(sec)+0.5)*secH
		py, pz, pitch := mgrgdTrackPose(sCenter, vertTopY, trackZ, curveR)
		secXf := mgrgdTranslate(0, py, pz).then(mgrgdRotX(pitch))
		isTop := sec == numSections-1
		isBottom := sec == 0

		if isTop {
			// Top section with glazed transom window row.
			mgrgdAddTransomSection(b, secXf, panelW, secH-0.008, panelThick, numCols)
		} else {
			// Solid recessed raised-panel residential section.
			b.doorPanel.addBox(secXf, panelW, secH-0.008, panelThick)

			colW := (panelW - 0.16) / float64(numCols)
			for c := 0; c < numCols; c++ {
				cx := -panelW*0.5 + 0.08 + (float64(c)+0.5)*colW
				cofferW := colW - 0.10
				cofferH := secH - 0.14
				if cofferW > 0.12 && cofferH > 0.12 {
					// Outer recessed frame border rails on exterior (+Z) face.
					frameZ := panelThick*0.5 + 0.007
					b.doorPanel.addBox(secXf.then(mgrgdTranslate(cx, cofferH*0.5-0.018, frameZ)), cofferW, 0.036, 0.014)
					b.doorPanel.addBox(secXf.then(mgrgdTranslate(cx, -cofferH*0.5+0.018, frameZ)), cofferW, 0.036, 0.014)
					b.doorPanel.addBox(secXf.then(mgrgdTranslate(cx-cofferW*0.5+0.018, 0, frameZ)), 0.036, cofferH-0.072, 0.014)
					b.doorPanel.addBox(secXf.then(mgrgdTranslate(cx+cofferW*0.5-0.018, 0, frameZ)), 0.036, cofferH-0.072, 0.014)
					// Raised inner panel island.
					b.doorPanel.addBox(secXf.then(mgrgdTranslate(cx, 0, panelThick*0.5+0.010)), cofferW-0.11, cofferH-0.11, 0.018)
				}
			}
		}

		// Bottom weather-seal rubber astragal and exterior lift handle.
		if isBottom {
			b.rubberSeal.addBox(secXf.then(mgrgdTranslate(0, -secH*0.5+0.012, 0)), panelW, 0.036, panelThick+0.010)
			// Exterior center lift handle and lock cylinder.
			handleZ := panelThick*0.5 + 0.024
			b.hardware.addBox(secXf.then(mgrgdTranslate(0, -0.02, handleZ)), 0.18, 0.022, 0.020)
			b.hardware.addBox(secXf.then(mgrgdTranslate(-0.075, -0.02, panelThick*0.5+0.012)), 0.022, 0.032, 0.024)
			b.hardware.addBox(secXf.then(mgrgdTranslate(0.075, -0.02, panelThick*0.5+0.012)), 0.022, 0.032, 0.024)
		}

		// Interior steel hinges along the top seam and side guide rollers.
		if !isTop {
			for c := 0; c <= numCols; c++ {
				hx := -panelW*0.5 + 0.09 + (panelW-0.18)*float64(c)/float64(numCols)
				b.trackSteel.addBox(secXf.then(mgrgdTranslate(hx, secH*0.5-0.004, -panelThick*0.5-0.012)), 0.044, 0.095, 0.020)
			}
		}
		for _, side := range []float64{-1, 1} {
			rXf := secXf.then(mgrgdTranslate(side*(panelW*0.5+0.025), 0, -panelThick*0.5-0.012)).then(mgrgdRotZ(math.Pi * 0.5))
			b.hardware.addCylinder(rXf, 0.018, 0.018, 0.036, 10, true, true)
		}
	}
}

func mgrgdAddTransomSection(b *mgrgdBuckets, secXf mgrgdTransform, panelW, secH, panelThick float64, numCols int) {
	railH := math.Max(0.07, secH*0.18)
	winH := secH - 2.0*railH
	if winH < 0.12 {
		b.doorPanel.addBox(secXf, panelW, secH, panelThick)
		return
	}
	// Top and bottom solid rails of the transom section.
	b.doorPanel.addBox(secXf.then(mgrgdTranslate(0, secH*0.5-railH*0.5, 0)), panelW, railH, panelThick)
	b.doorPanel.addBox(secXf.then(mgrgdTranslate(0, -secH*0.5+railH*0.5, 0)), panelW, railH, panelThick)

	stileW := 0.09
	spanW := panelW - stileW*float64(numCols+1)
	winW := spanW / float64(numCols)
	if winW < 0.12 {
		b.doorPanel.addBox(secXf, panelW, secH, panelThick)
		return
	}

	// Vertical stiles between windows.
	for i := 0; i <= numCols; i++ {
		sx := -panelW*0.5 + stileW*0.5 + float64(i)*(winW+stileW)
		b.doorPanel.addBox(secXf.then(mgrgdTranslate(sx, 0, 0)), stileW, winH, panelThick)
	}

	// Glazed window lites with exterior perimeter trim and cross muntins.
	for c := 0; c < numCols; c++ {
		wx := -panelW*0.5 + stileW + winW*0.5 + float64(c)*(winW+stileW)
		// Glass pane.
		b.glazing.addBox(secXf.then(mgrgdTranslate(wx, 0, 0)), winW, winH, 0.014)
		// Decorative cross muntins (vertical + horizontal).
		b.doorPanel.addBox(secXf.then(mgrgdTranslate(wx, 0, 0.010)), 0.018, winH, 0.016)
		b.doorPanel.addBox(secXf.then(mgrgdTranslate(wx, 0, 0.010)), winW, 0.018, 0.016)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Commercial Galvanized Corrugated Steel Roll-Up Shutter Door
// -----------------------------------------------------------------------------

func mgrgdBuildRollupDoor(b *mgrgdBuckets, opts mgrgdOptions, rng *mgrgdRNG) {
	jambW := 0.18
	headerH := 0.44
	mgrgdBuildJambSurround(b, opts, jambW, headerH)
	mgrgdBuildKeypadAndIndicators(b, opts, jambW, headerH, rng)
	mgrgdBuildBollards(b, opts, jambW, rng)

	w := opts.Width
	h := opts.Height
	halfW := w * 0.5
	curtainZ := opts.Depth*0.5 - 0.13

	// Deep commercial U-channel side guide rails.
	guideD := 0.085
	guideW := 0.068
	for _, side := range []float64{-1, 1} {
		gx := side * (halfW + guideW*0.35)
		// Back web + front and rear guide flanges.
		b.trackSteel.addBox(mgrgdTranslate(gx+side*0.022, h*0.5, curtainZ), 0.020, h, guideD)
		b.trackSteel.addBox(mgrgdTranslate(gx, h*0.5, curtainZ+guideD*0.5-0.010), guideW, h, 0.018)
		b.trackSteel.addBox(mgrgdTranslate(gx, h*0.5, curtainZ-guideD*0.5+0.010), guideW, h, 0.018)
		// Bolted wall angle clip tabs.
		numClips := int(math.Max(4, math.Round(h/0.65)))
		for i := 0; i < numClips; i++ {
			cy := 0.22 + (h-0.44)*float64(i)/float64(numClips-1)
			b.hardware.addBox(mgrgdTranslate(gx+side*0.044, cy, curtainZ+0.020), 0.040, 0.060, 0.042)
		}
	}

	// Overhead cylindrical drum hood enclosure (mounted behind/above the lintel).
	hoodR := math.Min(0.28, 0.18+h*0.025)
	hoodH := hoodR*2.0 + 0.08
	hoodD := math.Max(hoodR*2.0+0.10, opts.Depth*0.72)
	hoodW := w + 0.30
	hoodY := h + hoodH*0.5 - 0.02
	hoodZ := curtainZ - hoodD*0.35

	// Sheet-metal drum hood shell (top, front, rear, and chamfered bottom lip, leaving throat open for curtain).
	b.trackSteel.addBox(mgrgdTranslate(0, hoodY+hoodH*0.5-0.012, hoodZ), hoodW, 0.024, hoodD)
	b.trackSteel.addBox(mgrgdTranslate(0, hoodY, hoodZ+hoodD*0.5-0.012), hoodW, hoodH, 0.024)
	b.trackSteel.addBox(mgrgdTranslate(0, hoodY, hoodZ-hoodD*0.5+0.012), hoodW, hoodH, 0.024)
	// End-plate steel brackets supporting the barrel shaft.
	for _, side := range []float64{-1, 1} {
		b.trackSteel.addBox(mgrgdTranslate(side*(hoodW*0.5+0.014), hoodY, hoodZ), 0.028, hoodH+0.04, hoodD+0.04)
	}

	// Internal rolled steel curtain drum coil (grows slightly in diameter as -open increases).
	coilR := hoodR * (0.48 + 0.34*opts.Open)
	drumXf := mgrgdTranslate(0, hoodY, hoodZ).then(mgrgdRotZ(math.Pi * 0.5))
	b.doorPanel.addCylinder(drumXf, coilR, coilR, w+0.04, 18, true, true)
	// Steel barrel axle shaft protruding through endplates.
	b.hardware.addCylinder(drumXf, 0.028, 0.028, hoodW+0.16, 12, true, true)

	// Hanging corrugated galvanized steel curtain slats.
	bottomY := opts.Open * (h - 0.24)
	curtainH := h - bottomY
	slatPitch := 0.082
	numSlats := int(math.Max(2, math.Floor(curtainH/slatPitch)))
	actualPitch := curtainH / float64(numSlats)
	slatW := w + 0.02

	for i := 0; i < numSlats; i++ {
		sy := bottomY + (float64(i)+0.5)*actualPitch
		// Three-band corrugated rib profile per slat: recessed seam + raised crown + recessed seam.
		b.doorPanel.addBox(mgrgdTranslate(0, sy, curtainZ), slatW, actualPitch*0.94, 0.020)
		b.doorPanel.addBox(mgrgdTranslate(0, sy, curtainZ+0.010), slatW-0.02, actualPitch*0.48, 0.014)
		// Subtle horizontal bead ridge on exterior.
		b.doorPanel.addBox(mgrgdTranslate(0, sy+actualPitch*0.36, curtainZ+0.008), slatW-0.02, 0.010, 0.012)
	}

	// Bottom heavy T-bar reinforcement angle, rubber astragal, slide bolts, and lift handles.
	barY := bottomY + 0.032
	b.trackSteel.addBox(mgrgdTranslate(0, barY, curtainZ+0.006), w-0.01, 0.056, 0.052)
	b.rubberSeal.addBox(mgrgdTranslate(0, bottomY+0.012, curtainZ), w-0.01, 0.028, 0.042)
	for _, side := range []float64{-1, 1} {
		// Dual step lift handles.
		hx := side * math.Min(0.75, w*0.24)
		b.hardware.addBox(mgrgdTranslate(hx, barY+0.022, curtainZ+0.044), 0.14, 0.020, 0.028)
		// Side slide-bolt lock housing near jambs.
		b.hardware.addBox(mgrgdTranslate(side*(halfW-0.14), barY+0.035, curtainZ+0.034), 0.12, 0.032, 0.024)
	}

	// Side-mounted chain hoist sprocket housing & hanging loop pull chain on right side.
	hoistX := hoodW*0.5 + 0.068
	hoistXf := mgrgdTranslate(hoistX, hoodY, hoodZ).then(mgrgdRotZ(math.Pi * 0.5))
	b.hardware.addCylinder(hoistXf, 0.105, 0.105, 0.048, 16, true, true)
	b.trackSteel.addBox(mgrgdTranslate(hoistX+0.012, hoodY+0.015, hoodZ), 0.064, 0.24, 0.24)

	// Hanging pull chain loop descending to waist height with wall keeper cleat.
	chainBotY := math.Max(0.85, h*0.32) + rng.rangeF(-0.04, 0.04)
	chainSpan := hoodY - chainBotY
	chainSteps := int(math.Max(10, math.Round(chainSpan/0.095)))
	for i := 0; i < chainSteps; i++ {
		cy := chainBotY + (float64(i)+0.5)*chainSpan/float64(chainSteps)
		// Front and rear chain strands.
		b.hardware.addBox(mgrgdTranslate(hoistX, cy, hoodZ+0.052), 0.014, 0.055, 0.014)
		b.hardware.addBox(mgrgdTranslate(hoistX, cy, hoodZ-0.052), 0.014, 0.055, 0.014)
	}
	// Bottom chain loop turn & wall chain keeper cleat.
	b.hardware.addBox(mgrgdTranslate(hoistX, chainBotY, hoodZ), 0.016, 0.018, 0.118)
	b.trackSteel.addBox(mgrgdTranslate(halfW+jambW*0.42, chainBotY+0.12, hoodZ), 0.042, 0.075, 0.036)
}

// -----------------------------------------------------------------------------
// Style 3: Industrial Firehouse / Auto-Shop Glazed Aluminum Sectional Bay Door
// -----------------------------------------------------------------------------

func mgrgdBuildGlazedDoor(b *mgrgdBuckets, opts mgrgdOptions, rng *mgrgdRNG) {
	jambW := 0.20
	headerH := 0.42
	mgrgdBuildJambSurround(b, opts, jambW, headerH)
	mgrgdBuildKeypadAndIndicators(b, opts, jambW, headerH, rng)
	mgrgdBuildBollards(b, opts, jambW, rng)

	w := opts.Width
	h := opts.Height
	trackZ := opts.Depth*0.5 - 0.12
	curveR := 0.34
	railLen := math.Max(h*0.90, opts.Depth+1.45)

	mgrgdBuildSectionalTracksAndSpring(b, opts, trackZ, curveR, railLen, true)

	// Ceiling-mounted industrial trolley opener rail & motor head unit.
	openerY := h + 0.24
	openerStartZ := trackZ - 0.10
	openerLen := railLen + 0.45
	b.trackSteel.addBox(mgrgdTranslate(0, openerY, openerStartZ-openerLen*0.5), 0.068, 0.052, openerLen)
	// Motor drive head box at rear of trolley rail.
	motorZ := openerStartZ - openerLen - 0.16
	b.hardware.addBox(mgrgdTranslate(0, openerY-0.04, motorZ), 0.34, 0.24, 0.42)
	b.trackSteel.addBox(mgrgdTranslate(-0.15, openerY+0.16, motorZ), 0.028, 0.28, 0.028)
	b.trackSteel.addBox(mgrgdTranslate(0.15, openerY+0.16, motorZ), 0.028, 0.28, 0.028)

	// Bold bay header fascia trim plate on exterior lintel.
	b.hardware.addBox(mgrgdTranslate(0, h+headerH*0.52, opts.Depth*0.5+0.046), math.Min(w*0.52, 1.8), headerH*0.42, 0.022)

	// Articulated full-view aluminum sections.
	numSections := int(math.Round(h / 0.62))
	if numSections < 4 {
		numSections = 4
	}
	if numSections > 8 {
		numSections = 8
	}
	secH := h / float64(numSections)
	panelThick := 0.058
	panelW := w - 0.016

	numCols := int(math.Round(w / 0.88))
	if numCols < 3 {
		numCols = 3
	}
	if numCols > 8 {
		numCols = 8
	}

	liftDist := opts.Open * (h - 0.12)
	vertTopY := h - curveR

	for sec := 0; sec < numSections; sec++ {
		sCenter := liftDist + (float64(sec)+0.5)*secH
		py, pz, pitch := mgrgdTrackPose(sCenter, vertTopY, trackZ, curveR)
		secXf := mgrgdTranslate(0, py, pz).then(mgrgdRotX(pitch))
		isBottom := sec == 0
		isTop := sec == numSections-1

		if isBottom {
			// Insulated heavy-duty ribbed aluminum kick-panel bottom section.
			b.doorPanel.addBox(secXf, panelW, secH-0.008, panelThick)
			// Horizontal impact bumper ribs.
			for _, ry := range []float64{-secH * 0.22, 0, secH * 0.22} {
				b.doorPanel.addBox(secXf.then(mgrgdTranslate(0, ry, panelThick*0.5+0.008)), panelW-0.08, 0.028, 0.016)
			}
			// Rubber bottom astragal weather-seal.
			b.rubberSeal.addBox(secXf.then(mgrgdTranslate(0, -secH*0.5+0.014, 0)), panelW, 0.040, panelThick+0.012)
			// Commercial lift bar handle.
			b.hardware.addBox(secXf.then(mgrgdTranslate(0, 0.04, panelThick*0.5+0.032)), 0.28, 0.024, 0.022)
			b.hardware.addBox(secXf.then(mgrgdTranslate(-0.12, 0.04, panelThick*0.5+0.016)), 0.024, 0.036, 0.026)
			b.hardware.addBox(secXf.then(mgrgdTranslate(0.12, 0.04, panelThick*0.5+0.016)), 0.024, 0.036, 0.026)
		} else {
			// Full-view extruded aluminum glazed bay section.
			railH := 0.068
			winH := secH - 0.008 - 2.0*railH
			stileW := 0.068
			winW := (panelW - stileW*float64(numCols+1)) / float64(numCols)

			// Top and bottom extruded aluminum rails.
			b.doorPanel.addBox(secXf.then(mgrgdTranslate(0, (secH-0.008)*0.5-railH*0.5, 0)), panelW, railH, panelThick)
			b.doorPanel.addBox(secXf.then(mgrgdTranslate(0, -(secH-0.008)*0.5+railH*0.5, 0)), panelW, railH, panelThick)

			if winW > 0.10 && winH > 0.10 {
				// Vertical extruded aluminum stiles.
				for i := 0; i <= numCols; i++ {
					sx := -panelW*0.5 + stileW*0.5 + float64(i)*(winW+stileW)
					b.doorPanel.addBox(secXf.then(mgrgdTranslate(sx, 0, 0)), stileW, winH, panelThick)
				}
				// Full-view glass panes with perimeter rubber glazing gaskets.
				for c := 0; c < numCols; c++ {
					wx := -panelW*0.5 + stileW + winW*0.5 + float64(c)*(winW+stileW)
					b.glazing.addBox(secXf.then(mgrgdTranslate(wx, 0, 0)), winW-0.012, winH-0.012, 0.016)
					// Top/bottom glazing rubber gasket strips.
					b.rubberSeal.addBox(secXf.then(mgrgdTranslate(wx, winH*0.5-0.007, 0)), winW, 0.014, 0.028)
					b.rubberSeal.addBox(secXf.then(mgrgdTranslate(wx, -winH*0.5+0.007, 0)), winW, 0.014, 0.028)
				}
			} else {
				b.doorPanel.addBox(secXf, panelW, secH-0.008, panelThick)
			}
		}

		// Heavy-duty interior steel struts & hinge brackets.
		b.trackSteel.addBox(secXf.then(mgrgdTranslate(0, 0, -panelThick*0.5-0.022)), panelW-0.12, 0.032, 0.040)
		if !isTop {
			for c := 0; c <= numCols; c++ {
				hx := -panelW*0.5 + 0.08 + (panelW-0.16)*float64(c)/float64(numCols)
				b.trackSteel.addBox(secXf.then(mgrgdTranslate(hx, secH*0.5-0.004, -panelThick*0.5-0.014)), 0.050, 0.11, 0.024)
			}
		}
		for _, side := range []float64{-1, 1} {
			rXf := secXf.then(mgrgdTranslate(side*(panelW*0.5+0.030), 0, -panelThick*0.5-0.014)).then(mgrgdRotZ(math.Pi * 0.5))
			b.hardware.addCylinder(rXf, 0.022, 0.022, 0.044, 10, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Scene assembly & GLB export
// -----------------------------------------------------------------------------

func mgrgdBuildScene(opts mgrgdOptions) (*scenemodel.Built, mgrgdReport, error) {
	rng := mgrgdNewRNG(opts.Seed)
	b := mgrgdNewBuckets()

	switch opts.Style {
	case mgrgdStyleSectional:
		mgrgdBuildSectionalDoor(b, opts, rng)
	case mgrgdStyleRollup:
		mgrgdBuildRollupDoor(b, opts, rng)
	case mgrgdStyleGlazed:
		mgrgdBuildGlazedDoor(b, opts, rng)
	default:
		return nil, mgrgdReport{}, fmt.Errorf("gen mesh garagedoor: unsupported style %q", opts.Style)
	}

	// Ground geometry cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shiftY := float32(minY)
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= shiftY
			}
		}
	}

	pal := mgrgdBuildPalette(opts.Style, opts.Material, opts.Open, opts.Lit)
	makeMat := func(name string, rgb [3]float32, rough, metal float32, emissive math3d.Vec3) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness: rough,
			Metallic:  metal,
			Emissive:  emissive,
		}
	}

	type mgrgdSpecMat struct {
		mesh *mgrgdSubmesh
		mat  scenemodel.Material
	}
	specs := []mgrgdSpecMat{
		{b.doorPanel, makeMat("garagedoor_panel", pal.doorPanel, pal.doorRough, pal.doorMetal, math3d.Vec3{})},
		{b.wallJamb, makeMat("garagedoor_wall_jamb", pal.wallJamb, pal.wallRough, pal.wallMetal, math3d.Vec3{})},
		{b.trackSteel, makeMat("garagedoor_track_steel", pal.trackSteel, pal.trackRough, pal.trackMetal, math3d.Vec3{})},
		{b.glazing, makeMat("garagedoor_glazing", pal.glazing, 0.12, 0.08, math3d.Vec3{})},
		{b.rubberSeal, makeMat("garagedoor_rubber_seal", pal.rubberSeal, 0.86, 0.04, math3d.Vec3{})},
		{b.hardware, makeMat("garagedoor_hardware", pal.hardware, pal.hardwareRough, pal.hardwareMetal, math3d.Vec3{})},
		{b.bollard, makeMat("garagedoor_bollard", pal.bollard, 0.34, 0.32, math3d.Vec3{})},
		{b.bollardStripe, makeMat("garagedoor_bollard_stripe", pal.bollardStripe, 0.52, 0.18, math3d.Vec3{})},
		{b.indicatorLit, makeMat("garagedoor_indicator_lit", pal.indicatorCol, 0.18, 0.05, pal.indicatorEm)},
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
	node := scene3d.NewNode("garage_door")
	if err := root.AddChild(node); err != nil {
		return nil, mgrgdReport{}, fmt.Errorf("gen mesh garagedoor: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"garage_door": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "garage_door",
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

	rep := mgrgdReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Open:        opts.Open,
		Lit:         opts.Lit,
		Bollards:    opts.Bollards,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mgrgdCleanVec3(bMin),
		BoundsMax:   mgrgdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgrgdWriteGLB(outPath string, opts mgrgdOptions) (mgrgdReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgrgdReport{}, errors.New("gen mesh garagedoor: output path is required")
	}
	built, rep, err := mgrgdBuildScene(opts)
	if err != nil {
		return mgrgdReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgrgdReport{}, fmt.Errorf("gen mesh garagedoor: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgrgdReport{}, fmt.Errorf("gen mesh garagedoor: mkdir: %w", err)
	}
	if err := mgrgdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgrgdReport{}, fmt.Errorf("gen mesh garagedoor: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mgrgdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshgaragedoor-*.tmp")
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

func mgrgdCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
