package meshla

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
	mlncrStyleStunt     = "stunt"
	mlncrStyleMotocross = "motocross"
	mlncrStyleSciFi     = "scifi"

	mlncrMatSteel     = "steel"
	mlncrMatTimber    = "timber"
	mlncrMatAlloy     = "alloy"
	mlncrMatWeathered = "weathered"
	mlncrMatNeon      = "neon"

	mlncrDefaultStyle      = mlncrStyleStunt
	mlncrDefaultCurve      = 0.55
	mlncrDefaultGuardrails = true
	mlncrDefaultLit        = true
	mlncrDefaultMaterial   = ""
	mlncrDefaultSeed       = int64(1)

	mlncrMinLength = 4.0
	mlncrMaxLength = 40.0
	mlncrMinWidth  = 2.0
	mlncrMaxWidth  = 20.0
	mlncrMinHeight = 1.0
	mlncrMaxHeight = 14.0
)

var MeshlaunchrampCommand = &clikit.Command{
	Name:    "meshlaunchramp",
	Summary: "Generate procedural vehicle launch ramp GLBs (stunt, motocross, scifi)",
	Define:  mlncrDefine,
}

type mlncrOptions struct {
	Style      string
	Length     float64
	Width      float64
	Height     float64
	Curve      float64
	Guardrails bool
	Lit        bool
	Material   string
	Seed       int64
}

type mlncrReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Curve       float64    `json:"curve"`
	Guardrails  bool       `json:"guardrails"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mlncrResult struct {
	clikit.Result
	mlncrReport
}

func mlncrValidStyle(s string) bool {
	switch s {
	case mlncrStyleStunt, mlncrStyleMotocross, mlncrStyleSciFi:
		return true
	default:
		return false
	}
}

func mlncrValidMaterial(m string) bool {
	switch m {
	case mlncrMatSteel, mlncrMatTimber, mlncrMatAlloy, mlncrMatWeathered, mlncrMatNeon:
		return true
	default:
		return false
	}
}

func mlncrDefaultDims(style string) (length, width, height float64) {
	switch style {
	case mlncrStyleMotocross:
		return 9.5, 4.2, 3.0
	case mlncrStyleSciFi:
		return 16.0, 7.5, 4.4
	default:
		return 12.0, 6.0, 3.6
	}
}

func mlncrDefaultMaterialForStyle(style string) string {
	switch style {
	case mlncrStyleMotocross:
		return mlncrMatTimber
	case mlncrStyleSciFi:
		return mlncrMatAlloy
	default:
		return mlncrMatSteel
	}
}

func mlncrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mlncrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		style      string
		length     float64
		width      float64
		height     float64
		curve      float64
		guardrails bool
		lit        bool
		material   string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mlncrDefaultStyle, "launch ramp `style`: stunt, motocross, or scifi")
	fs.Float64Var(&length, "length", 0, "overall ramp `length` in meters (0 uses style default; 4.0..40.0)")
	fs.Float64Var(&width, "width", 0, "overall ramp deck `width` in meters (0 uses style default; 2.0..20.0)")
	fs.Float64Var(&height, "height", 0, "takeoff lip `height` in meters (0 uses style default; 1.0..14.0)")
	fs.Float64Var(&curve, "curve", mlncrDefaultCurve, "ramp profile concavity `factor` in [0.0, 1.0] (0 = straight wedge, 1 = steep kicker)")
	fs.BoolVar(&guardrails, "guardrails", mlncrDefaultGuardrails, "include side safety guardrails and chevron guide strips")
	fs.BoolVar(&lit, "lit", mlncrDefaultLit, "enable glowing directional boost chevrons and edge runway lights")
	fs.StringVar(&material, "material", mlncrDefaultMaterial, "material `preset`: steel, timber, alloy, weathered, or neon (empty uses style default)")
	fs.Int64Var(&seed, "seed", mlncrDefaultSeed, "deterministic PRNG `seed` for structural and surface detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh launchramp takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh launchramp needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mlncrValidStyle(styleNorm) {
			return clikit.Usagef("-style must be stunt, motocross, or scifi, got %q", style)
		}

		defL, defW, defH := mlncrDefaultDims(styleNorm)
		if !mlncrIsFinite(length) || (length != 0 && (length < mlncrMinLength || length > mlncrMaxLength)) {
			return clikit.Usagef("-length must be 0 or finite in [%.1f, %.1f], got %v", mlncrMinLength, mlncrMaxLength, length)
		}
		if length == 0 {
			length = defL
		}
		if !mlncrIsFinite(width) || (width != 0 && (width < mlncrMinWidth || width > mlncrMaxWidth)) {
			return clikit.Usagef("-width must be 0 or finite in [%.1f, %.1f], got %v", mlncrMinWidth, mlncrMaxWidth, width)
		}
		if width == 0 {
			width = defW
		}
		if !mlncrIsFinite(height) || (height != 0 && (height < mlncrMinHeight || height > mlncrMaxHeight)) {
			return clikit.Usagef("-height must be 0 or finite in [%.1f, %.1f], got %v", mlncrMinHeight, mlncrMaxHeight, height)
		}
		if height == 0 {
			height = defH
		}
		if !mlncrIsFinite(curve) || curve < 0.0 || curve > 1.0 {
			return clikit.Usagef("-curve must be finite and in [0.0, 1.0], got %v", curve)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if matNorm == "" {
			matNorm = mlncrDefaultMaterialForStyle(styleNorm)
		} else if !mlncrValidMaterial(matNorm) {
			return clikit.Usagef("-material must be steel, timber, alloy, weathered, or neon, got %q", material)
		}

		opts := mlncrOptions{
			Style:      styleNorm,
			Length:     length,
			Width:      width,
			Height:     height,
			Curve:      curve,
			Guardrails: guardrails,
			Lit:        lit,
			Material:   matNorm,
			Seed:       seed,
		}

		rep, err := mlncrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlncrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshlaunchramp"},
			mlncrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, length=%.2f, width=%.2f, height=%.2f, curve=%.2f, guardrails=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Length, rep.Width, rep.Height, rep.Curve, rep.Guardrails, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mlncrRNG struct {
	state uint64
}

func mlncrNewRNG(seed int64) *mlncrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mlncrRNG{state: s}
}

func (r *mlncrRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mlncrRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mlncrRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mlncrTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mlncrIdentity() mlncrTransform {
	return mlncrTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mlncrTranslate(x, y, z float64) mlncrTransform {
	t := mlncrIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mlncrRotX(rad float64) mlncrTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mlncrTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mlncrRotY(rad float64) mlncrTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mlncrTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mlncrRotZ(rad float64) mlncrTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mlncrTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mlncrTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mlncrTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mlncrTransform) then(local mlncrTransform) mlncrTransform {
	return mlncrTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mlncrTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mlncrTransform) normal(x, y, z float64) math3d.Vec3 {
	v := t.vec(x, y, z)
	n := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if n < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := 1.0 / n
	return math3d.Vec3{X: float32(v[0] * inv), Y: float32(v[1] * inv), Z: float32(v[2] * inv)}
}

// -----------------------------------------------------------------------------
// Ramp curve profile math
// -----------------------------------------------------------------------------

func mlncrRampPower(curve float64) float64 {
	return 1.0 + 1.65*curve
}

func mlncrRampZ(u, length float64) float64 {
	return (u - 0.5) * length
}

func mlncrRampY(u, height, curve float64) float64 {
	if u <= 0 {
		return 0
	}
	if u >= 1 {
		return height
	}
	return height * math.Pow(u, mlncrRampPower(curve))
}

func mlncrRampSlope(u, length, height, curve float64) float64 {
	p := mlncrRampPower(curve)
	if u <= 0 {
		if p > 1.0001 {
			return 0
		}
		return height / length
	}
	if u > 1 {
		u = 1
	}
	return (height * p * math.Pow(u, p-1.0)) / length
}

// mlncrRampFrame returns a right-handed orthonormal frame resting on the ramp
// surface at normalized longitudinal coordinate u in [0, 1] and lateral x.
func mlncrRampFrame(u, x, length, height, curve float64) mlncrTransform {
	z := mlncrRampZ(u, length)
	y := mlncrRampY(u, height, curve)
	slope := mlncrRampSlope(u, length, height, curve)
	inv := 1.0 / math.Sqrt(1.0+slope*slope)
	ty := slope * inv
	tz := inv
	return mlncrTransform{
		pos:   [3]float64{x, y, z},
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, tz, -ty},
		fwd:   [3]float64{0, ty, tz},
	}
}

// -----------------------------------------------------------------------------
// Submesh accumulator & primitive builders
// -----------------------------------------------------------------------------

type mlncrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mlncrBuckets struct {
	deck      *mlncrSubmesh
	frame     *mlncrSubmesh
	guardrail *mlncrSubmesh
	chevron   *mlncrSubmesh
	darkMetal *mlncrSubmesh
	boostGlow *mlncrSubmesh
	edgeLight *mlncrSubmesh
}

func mlncrNewBuckets() *mlncrBuckets {
	return &mlncrBuckets{
		deck:      &mlncrSubmesh{},
		frame:     &mlncrSubmesh{},
		guardrail: &mlncrSubmesh{},
		chevron:   &mlncrSubmesh{},
		darkMetal: &mlncrSubmesh{},
		boostGlow: &mlncrSubmesh{},
		edgeLight: &mlncrSubmesh{},
	}
}

func (b *mlncrBuckets) all() []*mlncrSubmesh {
	return []*mlncrSubmesh{
		b.deck, b.frame, b.guardrail, b.chevron,
		b.darkMetal, b.boostGlow, b.edgeLight,
	}
}

func (m *mlncrSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func mlncrFaceNormal(p0, p1, p2 math3d.Vec3) math3d.Vec3 {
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

func (m *mlncrSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, u0, v0, u1, v1 float32) {
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mlncrSubmesh) addQuadAuto(p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	n := mlncrFaceNormal(p0, p1, p2)
	m.addQuad(p0, p1, p2, p3, n, u0, v0, u1, v1)
}

func (m *mlncrSubmesh) addBox(t mlncrTransform, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	uX, uY, uZ := float32(sx), float32(sy), float32(sz)

	// +Z face
	m.addQuad(
		t.point(-hx, -hy, hz), t.point(hx, -hy, hz),
		t.point(hx, hy, hz), t.point(-hx, hy, hz),
		t.normal(0, 0, 1), 0, 0, uX, uY,
	)
	// -Z face
	m.addQuad(
		t.point(hx, -hy, -hz), t.point(-hx, -hy, -hz),
		t.point(-hx, hy, -hz), t.point(hx, hy, -hz),
		t.normal(0, 0, -1), 0, 0, uX, uY,
	)
	// +X face
	m.addQuad(
		t.point(hx, -hy, hz), t.point(hx, -hy, -hz),
		t.point(hx, hy, -hz), t.point(hx, hy, hz),
		t.normal(1, 0, 0), 0, 0, uZ, uY,
	)
	// -X face
	m.addQuad(
		t.point(-hx, -hy, -hz), t.point(-hx, -hy, hz),
		t.point(-hx, hy, hz), t.point(-hx, hy, -hz),
		t.normal(-1, 0, 0), 0, 0, uZ, uY,
	)
	// +Y face
	m.addQuad(
		t.point(-hx, hy, hz), t.point(hx, hy, hz),
		t.point(hx, hy, -hz), t.point(-hx, hy, -hz),
		t.normal(0, 1, 0), 0, 0, uX, uZ,
	)
	// -Y face
	m.addQuad(
		t.point(-hx, -hy, -hz), t.point(hx, -hy, -hz),
		t.point(hx, -hy, hz), t.point(-hx, -hy, hz),
		t.normal(0, -1, 0), 0, 0, uX, uZ,
	)
}

// addBeam creates a rectangular strut connecting p0 to p1 with cross-section w x h.
func (m *mlncrSubmesh) addBeam(p0, p1 [3]float64, w, h float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || w <= 1e-6 || h <= 1e-6 {
		return
	}
	invL := 1.0 / length
	fwd := [3]float64{dx * invL, dy * invL, dz * invL}
	ref := [3]float64{0, 1, 0}
	if math.Abs(fwd[1]) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	// right = normalize(ref x fwd)
	rx := ref[1]*fwd[2] - ref[2]*fwd[1]
	ry := ref[2]*fwd[0] - ref[0]*fwd[2]
	rz := ref[0]*fwd[1] - ref[1]*fwd[0]
	rl := math.Sqrt(rx*rx + ry*ry + rz*rz)
	if rl < 1e-12 {
		return
	}
	rx, ry, rz = rx/rl, ry/rl, rz/rl
	// up = fwd x right
	ux := fwd[1]*rz - fwd[2]*ry
	uy := fwd[2]*rx - fwd[0]*rz
	uz := fwd[0]*ry - fwd[1]*rx

	t := mlncrTransform{
		pos:   [3]float64{(p0[0] + p1[0]) * 0.5, (p0[1] + p1[1]) * 0.5, (p0[2] + p1[2]) * 0.5},
		right: [3]float64{rx, ry, rz},
		up:    [3]float64{ux, uy, uz},
		fwd:   fwd,
	}
	m.addBox(t, w, h, length)
}

// addCylinder creates a capped cylinder along local +Y centered at origin.
func (m *mlncrSubmesh) addCylinder(t mlncrTransform, rBot, rTop, height float64, segs int) {
	if height <= 1e-6 || segs < 3 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	hy := height * 0.5
	slope := (rBot - rTop) / height
	nLen := math.Sqrt(1.0 + slope*slope)
	ny := slope / nLen
	nr := 1.0 / nLen

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := t.point(rBot*c0, -hy, rBot*s0)
		p1 := t.point(rBot*c1, -hy, rBot*s1)
		p2 := t.point(rTop*c1, hy, rTop*s1)
		p3 := t.point(rTop*c0, hy, rTop*s0)

		n0 := t.normal(nr*c0, ny, nr*s0)
		n1 := t.normal(nr*c1, ny, nr*s1)

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		i0 := m.addVertex(p0, n0, u0, 0)
		i1 := m.addVertex(p1, n1, u1, 0)
		i2 := m.addVertex(p2, n1, u1, float32(height))
		i3 := m.addVertex(p3, n0, u0, float32(height))
		m.indices = append(m.indices, i0, i2, i1, i0, i3, i2)

		if rTop > 1e-6 {
			nTop := t.normal(0, 1, 0)
			ct := m.addVertex(t.point(0, hy, 0), nTop, 0.5, 0.5)
			v0 := m.addVertex(p3, nTop, float32(0.5+0.5*c0), float32(0.5+0.5*s0))
			v1 := m.addVertex(p2, nTop, float32(0.5+0.5*c1), float32(0.5+0.5*s1))
			m.indices = append(m.indices, ct, v1, v0)
		}
		if rBot > 1e-6 {
			nBot := t.normal(0, -1, 0)
			cb := m.addVertex(t.point(0, -hy, 0), nBot, 0.5, 0.5)
			v0 := m.addVertex(p0, nBot, float32(0.5+0.5*c0), float32(0.5+0.5*s0))
			v1 := m.addVertex(p1, nBot, float32(0.5+0.5*c1), float32(0.5+0.5*s1))
			m.indices = append(m.indices, cb, v0, v1)
		}
	}
}

// addChevron3D builds a raised V-shaped directional chevron pointing toward +Z
// in the given surface frame (resting slightly above y=0).
func (m *mlncrSubmesh) addChevron3D(t mlncrTransform, spanW, wingDepth, barThick, height float64) {
	if spanW <= 1e-4 || wingDepth <= 1e-4 || barThick <= 1e-4 || height <= 1e-4 {
		return
	}
	halfW := spanW * 0.5
	// Two angled rectangular wings meeting at the forward apex (0, height/2, +wingDepth/2).
	wingLen := math.Sqrt(halfW*halfW + wingDepth*wingDepth)
	angle := math.Atan2(wingDepth, halfW)

	for _, sx := range []float64{-1, 1} {
		midX := sx * halfW * 0.5
		midZ := 0.0
		wt := t.then(mlncrTranslate(midX, height*0.5, midZ)).then(mlncrRotY(sx * angle))
		m.addBox(wt, wingLen+barThick*0.28, height, barThick)
	}
}

// addExtrudedRampRibbon extrudes a curved deck slab between x0 and x1 along u in [uStart, uEnd]
// with top surface on the ramp profile and vertical thickness thick below it.
func (m *mlncrSubmesh) addExtrudedRampRibbon(x0, x1, uStart, uEnd, length, height, curve, topOffset, thick float64, segs int) {
	if segs < 2 || x1 <= x0 || uEnd <= uStart {
		return
	}
	uX := float32(x1 - x0)
	for i := 0; i < segs; i++ {
		u0 := uStart + (uEnd-uStart)*float64(i)/float64(segs)
		u1 := uStart + (uEnd-uStart)*float64(i+1)/float64(segs)

		z0 := mlncrRampZ(u0, length)
		z1 := mlncrRampZ(u1, length)
		y0 := mlncrRampY(u0, height, curve) + topOffset
		y1 := mlncrRampY(u1, height, curve) + topOffset
		yb0 := math.Max(0.0, y0-thick)
		yb1 := math.Max(0.0, y1-thick)

		v0 := float32(u0 * length)
		v1 := float32(u1 * length)

		// Top riding surface (+Y / outward normal)
		t0 := math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(z0)}
		t1 := math3d.Vec3{X: float32(x1), Y: float32(y0), Z: float32(z0)}
		t2 := math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(z1)}
		t3 := math3d.Vec3{X: float32(x0), Y: float32(y1), Z: float32(z1)}
		m.addQuadAuto(t0, t3, t2, t1, 0, v0, uX, v1)

		// Underside (-Y)
		b0 := math3d.Vec3{X: float32(x0), Y: float32(yb0), Z: float32(z0)}
		b1 := math3d.Vec3{X: float32(x1), Y: float32(yb0), Z: float32(z0)}
		b2 := math3d.Vec3{X: float32(x1), Y: float32(yb1), Z: float32(z1)}
		b3 := math3d.Vec3{X: float32(x0), Y: float32(yb1), Z: float32(z1)}
		m.addQuadAuto(b0, b1, b2, b3, 0, v0, uX, v1)

		// Left side (-X)
		m.addQuadAuto(b0, b3, t3, t0, v0, 0, v1, float32(thick))
		// Right side (+X)
		m.addQuadAuto(b1, t1, t2, b2, v0, 0, v1, float32(thick))

		if i == 0 {
			// Entry cap (-Z)
			m.addQuadAuto(b0, t0, t1, b1, 0, 0, uX, float32(thick))
		}
		if i == segs-1 {
			// Takeoff lip cap (+Z)
			m.addQuadAuto(b3, b2, t2, t3, 0, 0, uX, float32(thick))
		}
	}
}

// -----------------------------------------------------------------------------
// Shared structural components (under-deck cross-truss ribs, rear support
// towers, side safety guardrails, chevron guide strips, boost chevrons & lights)
// -----------------------------------------------------------------------------

func mlncrAddUnderDeckTruss(b *mlncrBuckets, opts mlncrOptions, deckThick, beamW, beamH float64, numStringers int) {
	L, W, H, curve := opts.Length, opts.Width, opts.Height, opts.Curve
	if numStringers < 2 {
		numStringers = 2
	}
	spanX := W - beamW*2.2
	xs := make([]float64, numStringers)
	for i := 0; i < numStringers; i++ {
		frac := float64(i) / float64(numStringers-1)
		xs[i] = -spanX*0.5 + frac*spanX
	}

	// Longitudinal curved lower chord + upper chord stringers and vertical/diagonal web struts.
	bays := int(math.Max(4, math.Round(L/1.8)))
	baseY := 0.08
	for _, x := range xs {
		// Ground runner skid beneath each stringer
		skidStart := mlncrRampZ(0.08, L)
		skidEnd := mlncrRampZ(1.0, L)
		skidLen := skidEnd - skidStart
		b.darkMetal.addBox(mlncrTranslate(x, baseY*0.5, (skidStart+skidEnd)*0.5), beamW*1.65, baseY, skidLen)

		for i := 0; i < bays; i++ {
			u0 := float64(i) / float64(bays)
			u1 := float64(i+1) / float64(bays)
			z0, z1 := mlncrRampZ(u0, L), mlncrRampZ(u1, L)
			yTop0 := math.Max(baseY+0.04, mlncrRampY(u0, H, curve)-deckThick)
			yTop1 := math.Max(baseY+0.04, mlncrRampY(u1, H, curve)-deckThick)

			// Upper sloped stringer chord
			b.frame.addBeam([3]float64{x, yTop0, z0}, [3]float64{x, yTop1, z1}, beamW, beamH)

			// Vertical post at u1 if tall enough
			if yTop1 > baseY+0.22 {
				b.frame.addBeam([3]float64{x, baseY, z1}, [3]float64{x, yTop1, z1}, beamW*0.88, beamW*0.88)
			}
			// Diagonal Warren truss bracing inside bay
			if yTop1 > baseY+0.35 {
				if i%2 == 0 {
					b.frame.addBeam([3]float64{x, baseY, z0}, [3]float64{x, yTop1, z1}, beamW*0.66, beamW*0.66)
				} else if yTop0 > baseY+0.25 {
					b.frame.addBeam([3]float64{x, yTop0, z0}, [3]float64{x, baseY, z1}, beamW*0.66, beamW*0.66)
				}
			}
		}
	}

	// Transverse under-deck cross-truss ribs & X-bracing between adjacent stringers.
	for i := 1; i <= bays; i++ {
		u := float64(i) / float64(bays)
		z := mlncrRampZ(u, L)
		yTop := math.Max(baseY+0.05, mlncrRampY(u, H, curve)-deckThick)
		// Top transverse cross-rib under the deck
		b.frame.addBeam([3]float64{xs[0], yTop, z}, [3]float64{xs[len(xs)-1], yTop, z}, beamW*0.85, beamH*0.85)
		// Bottom transverse tie-beam on ground skid
		if i >= 2 {
			b.darkMetal.addBeam([3]float64{xs[0], baseY + beamW*0.3, z}, [3]float64{xs[len(xs)-1], baseY + beamW*0.3, z}, beamW*0.8, beamW*0.65)
		}
		// Transverse X-bracing in deeper rear bays
		if yTop > 0.85 && i%2 == 0 {
			for s := 0; s < len(xs)-1; s++ {
				b.frame.addBeam([3]float64{xs[s], baseY + 0.08, z}, [3]float64{xs[s+1], yTop - 0.06, z}, beamW*0.55, beamW*0.55)
				b.frame.addBeam([3]float64{xs[s+1], baseY + 0.08, z}, [3]float64{xs[s], yTop - 0.06, z}, beamW*0.55, beamW*0.55)
			}
		}
	}
}

func mlncrAddRearSupportTowers(b *mlncrBuckets, opts mlncrOptions, deckThick, colW float64) {
	L, W, H := opts.Length, opts.Width, opts.Height
	zBack := L * 0.5
	towerDepth := math.Min(1.6, L*0.14)
	zInner := zBack - towerDepth
	topY := math.Max(0.4, H-deckThick*0.6)

	// Twin outer rear support towers (plus center tower on wide ramps).
	towerXs := []float64{-W*0.5 + colW*1.6, W*0.5 - colW*1.6}
	if W >= 6.4 {
		towerXs = append(towerXs, 0)
	}

	tiers := int(math.Max(2, math.Round(topY/1.25)))
	for _, tx := range towerXs {
		// Heavy bolted base anchor pad resting on y = 0
		padH := 0.14
		padW := colW * 3.2
		padD := towerDepth + colW*2.6
		b.darkMetal.addBox(mlncrTranslate(tx, padH*0.5, zBack-towerDepth*0.5), padW, padH, padD)

		// Anchor bolt heads on corners of base pad
		for _, bx := range []float64{-1, 1} {
			for _, bz := range []float64{-1, 1} {
				b.darkMetal.addCylinder(
					mlncrTranslate(tx+bx*(padW*0.36), padH+0.03, (zBack-towerDepth*0.5)+bz*(padD*0.38)),
					0.045, 0.045, 0.06, 6,
				)
			}
		}

		// Four-corner vertical/battered tower legs (pair at zBack, pair at zInner)
		legSpanX := colW * 1.15
		for _, sx := range []float64{-1, 1} {
			lx := tx + sx*legSpanX*0.5
			b.frame.addBeam([3]float64{lx, padH, zBack - colW*0.4}, [3]float64{lx, topY, zBack - colW*0.4}, colW*0.85, colW*0.85)
			yInnerTop := math.Max(padH+0.2, mlncrRampY(1.0-towerDepth/L, H, opts.Curve)-deckThick*0.6)
			b.frame.addBeam([3]float64{lx, padH, zInner}, [3]float64{lx, yInnerTop, zInner}, colW*0.80, colW*0.80)

			// Side diagonal cross-bracing between front and back legs of the tower
			for t := 0; t < tiers; t++ {
				f0 := float64(t) / float64(tiers)
				f1 := float64(t+1) / float64(tiers)
				yB0 := padH + (topY-padH)*f0
				yB1 := padH + (topY-padH)*f1
				yI0 := padH + (yInnerTop-padH)*f0
				yI1 := padH + (yInnerTop-padH)*f1
				b.frame.addBeam([3]float64{lx, yB0, zBack - colW*0.4}, [3]float64{lx, yI1, zInner}, colW*0.46, colW*0.46)
				b.frame.addBeam([3]float64{lx, yI0, zInner}, [3]float64{lx, yB1, zBack - colW*0.4}, colW*0.46, colW*0.46)
			}
		}

		// Rear face horizontal rungs & X-bracing on the tower
		for t := 0; t < tiers; t++ {
			f0 := float64(t) / float64(tiers)
			f1 := float64(t+1) / float64(tiers)
			y0 := padH + (topY-padH)*f0
			y1 := padH + (topY-padH)*f1
			lx0 := tx - legSpanX*0.5
			lx1 := tx + legSpanX*0.5
			b.frame.addBeam([3]float64{lx0, y1, zBack - colW*0.4}, [3]float64{lx1, y1, zBack - colW*0.4}, colW*0.55, colW*0.55)
			b.frame.addBeam([3]float64{lx0, y0, zBack - colW*0.4}, [3]float64{lx1, y1, zBack - colW*0.4}, colW*0.42, colW*0.42)
		}

		// Rear takeoff lip header gusset plate
		b.darkMetal.addBox(mlncrTranslate(tx, topY-colW*0.5, zBack-colW*0.4), legSpanX+colW*1.1, colW*1.1, colW*1.2)
	}

	// Full-width rear header beam tying all support towers together at the takeoff lip
	b.frame.addBox(mlncrTranslate(0, topY-colW*0.45, zBack-colW*0.45), W-colW*0.5, colW*1.1, colW*1.1)

	// Rear face hazard chevron warning bar across the back of the ramp
	barY := math.Max(0.45, topY*0.62)
	b.darkMetal.addBox(mlncrTranslate(0, barY, zBack-0.06), W-0.3, 0.28, 0.10)
	stripeCount := int(math.Max(4, math.Floor((W-0.6)/0.48)))
	stripeW := (W - 0.6) / float64(stripeCount)
	for i := 0; i < stripeCount; i++ {
		if i%2 == 0 {
			sx := -(W-0.6)*0.5 + (float64(i)+0.5)*stripeW
			b.chevron.addBox(mlncrTranslate(sx, barY, zBack+0.01), stripeW*0.72, 0.22, 0.05)
		}
	}
}

func mlncrAddGuardrailsAndGuideStrips(b *mlncrBuckets, opts mlncrOptions, railH float64) {
	if !opts.Guardrails {
		return
	}
	L, W, H, curve := opts.Length, opts.Width, opts.Height, opts.Curve
	edgeX := W*0.5 - 0.10
	postCount := int(math.Max(5, math.Round(L/1.45)))

	for _, sx := range []float64{-1, 1} {
		rx := sx * edgeX
		// Continuous safety curb along outer deck edge
		b.guardrail.addExtrudedRampRibbon(
			rx-0.09, rx+0.09, 0.02, 1.0, L, H, curve, 0.16, 0.18, postCount*2,
		)

		// Vertical stanchion posts along the ramp curve
		for i := 0; i <= postCount; i++ {
			u := 0.03 + 0.96*float64(i)/float64(postCount)
			z := mlncrRampZ(u, L)
			y := mlncrRampY(u, H, curve)
			// Stanchion post rises vertically for crisp silhouette
			b.guardrail.addBox(mlncrTranslate(rx, y+railH*0.5, z), 0.09, railH, 0.09)
			// Gusset foot bracket at deck edge
			b.darkMetal.addBox(mlncrTranslate(rx, y+0.09, z), 0.16, 0.14, 0.18)

			// Connect top and mid safety rails between consecutive posts
			if i > 0 {
				uPrev := 0.03 + 0.96*float64(i-1)/float64(postCount)
				zPrev := mlncrRampZ(uPrev, L)
				yPrev := mlncrRampY(uPrev, H, curve)
				b.guardrail.addBeam(
					[3]float64{rx, yPrev + railH*0.92, zPrev},
					[3]float64{rx, y + railH*0.92, z},
					0.08, 0.10,
				)
				b.guardrail.addBeam(
					[3]float64{rx, yPrev + railH*0.50, zPrev},
					[3]float64{rx, y + railH*0.50, z},
					0.06, 0.08,
				)
			}
		}

		// High-visibility chevron guide strips mounted along the inner face of the guardrail
		stripCount := int(math.Max(6, math.Round(L/1.15)))
		for i := 0; i < stripCount; i++ {
			u := 0.07 + 0.88*(float64(i)+0.5)/float64(stripCount)
			f := mlncrRampFrame(u, rx-sx*0.09, L, H, curve)
			if i%2 == 0 {
				// Angled caution chevron tile on the inner curb/rail face
				ct := f.then(mlncrTranslate(0, 0.24, 0)).then(mlncrRotX(0.28))
				b.chevron.addBox(ct, 0.04, 0.14, 0.42)
			} else {
				ct := f.then(mlncrTranslate(0, 0.24, 0))
				b.darkMetal.addBox(ct, 0.035, 0.14, 0.36)
			}
		}
	}
}

func mlncrAddBoostChevronsAndRunwayLights(b *mlncrBuckets, opts mlncrOptions, rng *mlncrRNG) {
	L, W, H, curve := opts.Length, opts.Width, opts.Height, opts.Curve

	// Directional boost chevrons running up the deck centerline
	chevronCount := int(math.Max(3, math.Round(L/2.3)))
	chevronSpan := math.Min(W*0.52, 2.8)
	wingDepth := math.Min(0.85, L/(float64(chevronCount)*2.4))
	barThick := math.Min(0.22, wingDepth*0.32)

	for i := 0; i < chevronCount; i++ {
		u := 0.14 + 0.76*float64(i)/math.Max(1, float64(chevronCount-1))
		f := mlncrRampFrame(u, 0, L, H, curve)

		// Recessed dark bezel plate beneath each chevron
		b.darkMetal.addBox(f.then(mlncrTranslate(0, 0.012, 0)), chevronSpan+0.24, 0.024, wingDepth+barThick*1.6)
		// Glowing directional chevron pointing toward takeoff lip (+Z)
		b.boostGlow.addChevron3D(f.then(mlncrTranslate(0, 0.024, 0)), chevronSpan, wingDepth, barThick, 0.036)
	}

	// Edge runway marker lights along both deck edges
	lightCount := int(math.Max(4, math.Round(L/1.75)))
	edgeX := W*0.5 - 0.28
	for _, sx := range []float64{-1, 1} {
		for i := 0; i < lightCount; i++ {
			u := 0.08 + 0.86*float64(i)/math.Max(1, float64(lightCount-1))
			f := mlncrRampFrame(u, sx*edgeX, L, H, curve)
			// Housing base
			b.darkMetal.addBox(f.then(mlncrTranslate(0, 0.03, 0)), 0.18, 0.06, 0.30)
			// Glowing runway lens
			b.edgeLight.addBox(f.then(mlncrTranslate(0, 0.068, 0)), 0.12, 0.035, 0.22)
		}
	}

	// Twin rear takeoff lip warning beacons on the back corners
	zBack := L * 0.5
	beaconJitter := rng.rangeF(-0.02, 0.02)
	for _, sx := range []float64{-1, 1} {
		bx := sx * (W*0.5 - 0.16)
		by := H + 0.18 + beaconJitter
		b.darkMetal.addCylinder(mlncrTranslate(bx, by-0.08, zBack-0.14), 0.10, 0.09, 0.16, 10)
		b.edgeLight.addCylinder(mlncrTranslate(bx, by+0.06, zBack-0.14), 0.085, 0.065, 0.14, 10)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Arcade Stunt Steel Truss Jump Ramp
// -----------------------------------------------------------------------------

func mlncrBuildStunt(b *mlncrBuckets, opts mlncrOptions, rng *mlncrRNG) {
	L, W, H, curve := opts.Length, opts.Width, opts.Height, opts.Curve
	deckThick := 0.18
	segs := int(math.Max(14, math.Round(L*1.6)))

	// Main curved diamond-plate steel riding deck
	b.deck.addExtrudedRampRibbon(-W*0.5, W*0.5, 0.0, 1.0, L, H, curve, 0.0, deckThick, segs)

	// Beveled steel entry toe-plate resting flush on y = 0 at z = -L/2
	toeLen := 0.55
	b.darkMetal.addBox(mlncrTranslate(0, 0.025, -L*0.5-toeLen*0.42), W+0.08, 0.05, toeLen)

	// Reinforced cylindrical takeoff coping bar at the launch lip
	lipT := mlncrTranslate(0, H-0.03, L*0.5+0.03).then(mlncrRotZ(math.Pi * 0.5))
	b.darkMetal.addCylinder(lipT, 0.08, 0.08, W+0.16, 12)

	// Transverse anti-slip grip cleats across the steel deck
	cleatCount := int(math.Max(8, math.Round(L*1.1)))
	for i := 1; i < cleatCount; i++ {
		u := float64(i) / float64(cleatCount)
		f := mlncrRampFrame(u, 0, L, H, curve)
		cleatH := 0.016 + rng.rangeF(0, 0.004)
		// Outer left/right wheel-track grip cleats (leaving centerline clear for boost chevrons)
		trackW := math.Max(0.45, W*0.18)
		for _, sx := range []float64{-1, 1} {
			tx := sx * (W * 0.33)
			b.darkMetal.addBox(f.then(mlncrTranslate(tx, cleatH*0.5, 0)), trackW, cleatH, 0.06)
		}
	}

	// Bold arcade side fascia plates with racing stripe panels
	for _, sx := range []float64{-1, 1} {
		fx := sx * (W*0.5 + 0.03)
		b.frame.addExtrudedRampRibbon(fx-0.04, fx+0.04, 0.04, 1.0, L, H, curve, 0.02, 0.34, segs)
		// Painted chevron accent stripe along outer side fascia
		b.chevron.addExtrudedRampRibbon(fx+sx*0.025-0.02, fx+sx*0.025+0.02, 0.12, 0.96, L, H, curve, -0.08, 0.12, segs)
	}

	// Structural under-deck cross-truss ribs & stringers
	numStringers := 3
	if W >= 7.0 {
		numStringers = 4
	}
	mlncrAddUnderDeckTruss(b, opts, deckThick, 0.16, 0.20, numStringers)

	// Rear structural steel lattice support towers
	mlncrAddRearSupportTowers(b, opts, deckThick, 0.22)

	// Side safety guardrails & chevron guide strips
	mlncrAddGuardrailsAndGuideStrips(b, opts, 0.78)

	// Directional boost chevrons & edge runway lights
	mlncrAddBoostChevronsAndRunwayLights(b, opts, rng)
}

// -----------------------------------------------------------------------------
// Style 2: Dirt-Track Timber Motocross Kicker Ramp
// -----------------------------------------------------------------------------

func mlncrBuildMotocross(b *mlncrBuckets, opts mlncrOptions, rng *mlncrRNG) {
	L, W, H, curve := opts.Length, opts.Width, opts.Height, opts.Curve
	deckThick := 0.16

	// Transverse heavy timber deck planks along the kicker curve
	plankCount := int(math.Max(16, math.Round(L*2.4)))
	for i := 0; i < plankCount; i++ {
		u0 := float64(i) / float64(plankCount)
		u1 := float64(i+1) / float64(plankCount)
		uMid := (u0 + u1) * 0.5
		dz := (u1 - u0) * L
		slope := mlncrRampSlope(uMid, L, H, curve)
		plankLen := dz * math.Sqrt(1.0+slope*slope) * 0.94
		thickVar := deckThick * rng.rangeF(0.92, 1.06)
		f := mlncrRampFrame(uMid, 0, L, H, curve)
		b.deck.addBox(f.then(mlncrTranslate(0, -thickVar*0.5, 0)), W, thickVar, plankLen)

		// Steel deck hold-down bolt strips along both outer edges every 3rd plank
		if i%3 == 0 {
			for _, sx := range []float64{-1, 1} {
				b.darkMetal.addBox(f.then(mlncrTranslate(sx*(W*0.5-0.14), 0.012, 0)), 0.08, 0.024, plankLen*0.85)
			}
		}
	}

	// Heavy steel entry transition plate so tires roll smoothly onto the timber kicker
	b.darkMetal.addBox(mlncrTranslate(0, 0.022, -L*0.5-0.28), W+0.06, 0.044, 0.62)

	// Metal-capped takeoff lip wear bar
	b.darkMetal.addBox(mlncrRampFrame(0.99, 0, L, H, curve).then(mlncrTranslate(0, -0.02, 0.04)), W+0.10, 0.10, 0.14)

	// Laminated curved timber cheek plates on both sides
	segs := int(math.Max(14, math.Round(L*1.5)))
	for _, sx := range []float64{-1, 1} {
		cx := sx * (W*0.5 + 0.06)
		b.frame.addExtrudedRampRibbon(cx-0.06, cx+0.06, 0.02, 1.0, L, H, curve, 0.04, 0.42, segs)
	}

	// Under-deck timber cross-truss ribs & cribbing joists
	numStringers := 3
	if W >= 6.0 {
		numStringers = 4
	}
	mlncrAddUnderDeckTruss(b, opts, deckThick, 0.18, 0.22, numStringers)

	// Rear timber-and-steel support towers with wide mud-sill skids
	mlncrAddRearSupportTowers(b, opts, deckThick, 0.24)

	// Rear diagonal kickstand stabilizer struts anchored behind the rear towers
	zBack := L * 0.5
	for _, sx := range []float64{-1, 1} {
		tx := sx * (W*0.5 - 0.36)
		b.darkMetal.addBeam([3]float64{tx, H * 0.68, zBack - 0.10}, [3]float64{tx, 0.08, zBack + 0.95}, 0.11, 0.11)
		b.darkMetal.addBox(mlncrTranslate(tx, 0.05, zBack+0.98), 0.36, 0.10, 0.36)
	}

	// Side timber rub-rails, guardrails & chevron guide strips
	mlncrAddGuardrailsAndGuideStrips(b, opts, 0.66)

	// Directional boost chevrons & trackside edge runway lights
	mlncrAddBoostChevronsAndRunwayLights(b, opts, rng)
}

// -----------------------------------------------------------------------------
// Style 3: Sci-Fi Mag-Lev Boost Accelerator Launch Ramp
// -----------------------------------------------------------------------------

func mlncrBuildSciFi(b *mlncrBuckets, opts mlncrOptions, rng *mlncrRNG) {
	L, W, H, curve := opts.Length, opts.Width, opts.Height, opts.Curve
	deckThick := 0.24
	segs := int(math.Max(18, math.Round(L*1.8)))

	// Central recessed electromagnetic accelerator trench flanked by twin alloy tracks
	trenchW := math.Min(W*0.34, 2.2)
	trackW := (W - trenchW) * 0.5

	// Left & right alloy riding decks
	b.deck.addExtrudedRampRibbon(-W*0.5, -trenchW*0.5, 0.0, 1.0, L, H, curve, 0.0, deckThick, segs)
	b.deck.addExtrudedRampRibbon(trenchW*0.5, W*0.5, 0.0, 1.0, L, H, curve, 0.0, deckThick, segs)
	// Recessed central mag-lev trench floor
	b.darkMetal.addExtrudedRampRibbon(-trenchW*0.5, trenchW*0.5, 0.0, 1.0, L, H, curve, -0.07, deckThick-0.05, segs)

	// Twin glowing plasma/mag-lev accelerator rails running continuously up the trench edges
	for _, sx := range []float64{-1, 1} {
		rx := sx * (trenchW*0.5 - 0.10)
		b.boostGlow.addExtrudedRampRibbon(rx-0.05, rx+0.05, 0.04, 0.99, L, H, curve, -0.01, 0.06, segs)
	}

	// Segmented cantilevered mag-lev accelerator coil fins along both outer flanks
	finCount := int(math.Max(6, math.Round(L/1.8)))
	for i := 0; i < finCount; i++ {
		u := 0.12 + 0.84*float64(i)/math.Max(1, float64(finCount-1))
		for _, sx := range []float64{-1, 1} {
			f := mlncrRampFrame(u, sx*(W*0.5+0.26), L, H, curve)
			// Armored pylon fin tilted slightly outward
			finT := f.then(mlncrTranslate(0, 0.32, 0)).then(mlncrRotZ(-sx * 0.24))
			b.frame.addBox(finT, 0.26, 0.82, 0.42)
			// Glowing mag-lev emitter core facing inward toward the ramp deck
			b.edgeLight.addBox(finT.then(mlncrTranslate(-sx*0.14, 0.16, 0)), 0.06, 0.38, 0.24)
			// Lower armored conduit fairing
			b.darkMetal.addBox(f.then(mlncrTranslate(-sx*0.10, -0.14, 0)), 0.34, 0.24, 0.56)
		}
	}

	// Sci-Fi beveled entry threshold & glowing lip plasma diffuser
	b.darkMetal.addBox(mlncrTranslate(0, 0.035, -L*0.5-0.36), W+0.40, 0.07, 0.78)
	lipFrame := mlncrRampFrame(1.0, 0, L, H, curve)
	b.darkMetal.addBox(lipFrame.then(mlncrTranslate(0, -0.08, 0.08)), W+0.26, 0.18, 0.20)
	b.boostGlow.addBox(lipFrame.then(mlncrTranslate(0, -0.04, 0.19)), W-0.40, 0.07, 0.05)

	// Under-deck exo-truss ribs & hydraulic/mag-lev core columns
	numStringers := 4
	if trackW < 1.2 {
		numStringers = 3
	}
	mlncrAddUnderDeckTruss(b, opts, deckThick, 0.20, 0.26, numStringers)

	// Rear armored support towers + cylindrical energy capacitor pods
	mlncrAddRearSupportTowers(b, opts, deckThick, 0.26)
	zBack := L * 0.5
	podH := math.Max(0.8, H*0.56)
	for _, sx := range []float64{-1, 1} {
		px := sx * (W * 0.26)
		b.darkMetal.addCylinder(mlncrTranslate(px, podH*0.5+0.14, zBack-0.75), 0.34, 0.34, podH, 12)
		b.edgeLight.addCylinder(mlncrTranslate(px, podH*0.5+0.14, zBack-0.75), 0.36, 0.36, podH*0.22, 12)
	}

	// Side energy-barrier guardrails & chevron guide strips
	mlncrAddGuardrailsAndGuideStrips(b, opts, 0.92)

	// Directional boost chevrons & edge runway lights
	mlncrAddBoostChevronsAndRunwayLights(b, opts, rng)
}

// -----------------------------------------------------------------------------
// Material palette & scene assembly
// -----------------------------------------------------------------------------

type mlncrPalette struct {
	deck      [3]float32
	deckR     float32
	deckM     float32
	frame     [3]float32
	frameR    float32
	frameM    float32
	guardrail [3]float32
	guardR    float32
	guardM    float32
	chevron   [3]float32
	chevronR  float32
	chevronM  float32
	darkMetal [3]float32
	darkR     float32
	darkM     float32
	boostCol  [3]float32
	boostEm   math3d.Vec3
	edgeCol   [3]float32
	edgeEm    math3d.Vec3
}

func mlncrResolvePalette(style, matPreset string, lit bool) mlncrPalette {
	p := mlncrPalette{
		deck:      [3]float32{0.34, 0.37, 0.41},
		deckR:     0.52,
		deckM:     0.72,
		frame:     [3]float32{0.78, 0.19, 0.14},
		frameR:    0.44,
		frameM:    0.58,
		guardrail: [3]float32{0.86, 0.87, 0.89},
		guardR:    0.38,
		guardM:    0.68,
		chevron:   [3]float32{0.96, 0.72, 0.08},
		chevronR:  0.42,
		chevronM:  0.12,
		darkMetal: [3]float32{0.14, 0.16, 0.18},
		darkR:     0.48,
		darkM:     0.82,
		boostCol:  [3]float32{0.16, 0.22, 0.24},
		edgeCol:   [3]float32{0.20, 0.18, 0.14},
	}

	switch matPreset {
	case mlncrMatTimber:
		p.deck = [3]float32{0.46, 0.32, 0.20}
		p.deckR = 0.82
		p.deckM = 0.04
		p.frame = [3]float32{0.34, 0.23, 0.14}
		p.frameR = 0.86
		p.frameM = 0.05
		p.guardrail = [3]float32{0.84, 0.44, 0.12}
		p.guardR = 0.64
		p.guardM = 0.12
		p.chevron = [3]float32{0.95, 0.78, 0.14}
		p.darkMetal = [3]float32{0.18, 0.18, 0.19}
		p.darkR = 0.56
		p.darkM = 0.76
	case mlncrMatAlloy:
		p.deck = [3]float32{0.22, 0.25, 0.30}
		p.deckR = 0.34
		p.deckM = 0.86
		p.frame = [3]float32{0.30, 0.35, 0.42}
		p.frameR = 0.30
		p.frameM = 0.90
		p.guardrail = [3]float32{0.62, 0.68, 0.76}
		p.guardR = 0.26
		p.guardM = 0.88
		p.chevron = [3]float32{0.14, 0.76, 0.92}
		p.chevronR = 0.28
		p.chevronM = 0.35
		p.darkMetal = [3]float32{0.10, 0.12, 0.16}
		p.darkR = 0.36
		p.darkM = 0.88
	case mlncrMatWeathered:
		p.deck = [3]float32{0.36, 0.31, 0.27}
		p.deckR = 0.78
		p.deckM = 0.48
		p.frame = [3]float32{0.48, 0.25, 0.16}
		p.frameR = 0.82
		p.frameM = 0.42
		p.guardrail = [3]float32{0.58, 0.54, 0.48}
		p.guardR = 0.74
		p.guardM = 0.36
		p.chevron = [3]float32{0.80, 0.58, 0.14}
		p.chevronR = 0.68
		p.chevronM = 0.10
		p.darkMetal = [3]float32{0.20, 0.17, 0.15}
		p.darkR = 0.76
		p.darkM = 0.58
	case mlncrMatNeon:
		p.deck = [3]float32{0.12, 0.13, 0.18}
		p.deckR = 0.32
		p.deckM = 0.78
		p.frame = [3]float32{0.18, 0.14, 0.28}
		p.frameR = 0.30
		p.frameM = 0.84
		p.guardrail = [3]float32{0.24, 0.22, 0.34}
		p.guardR = 0.28
		p.guardM = 0.82
		p.chevron = [3]float32{0.96, 0.18, 0.68}
		p.chevronR = 0.26
		p.chevronM = 0.25
		p.darkMetal = [3]float32{0.08, 0.08, 0.12}
		p.darkR = 0.34
		p.darkM = 0.86
	}

	if lit {
		switch {
		case matPreset == mlncrMatNeon:
			p.boostCol = [3]float32{0.12, 0.96, 1.0}
			p.boostEm = math3d.Vec3{X: 0.42, Y: 2.50, Z: 2.85}
			p.edgeCol = [3]float32{1.0, 0.18, 0.74}
			p.edgeEm = math3d.Vec3{X: 2.65, Y: 0.34, Z: 1.85}
		case style == mlncrStyleSciFi || matPreset == mlncrMatAlloy:
			p.boostCol = [3]float32{0.16, 0.88, 1.0}
			p.boostEm = math3d.Vec3{X: 0.36, Y: 2.20, Z: 2.75}
			p.edgeCol = [3]float32{0.28, 0.94, 0.84}
			p.edgeEm = math3d.Vec3{X: 0.44, Y: 1.95, Z: 1.72}
		case style == mlncrStyleMotocross:
			p.boostCol = [3]float32{1.0, 0.72, 0.16}
			p.boostEm = math3d.Vec3{X: 2.30, Y: 1.42, Z: 0.22}
			p.edgeCol = [3]float32{1.0, 0.88, 0.56}
			p.edgeEm = math3d.Vec3{X: 1.95, Y: 1.56, Z: 0.72}
		default: // stunt arcade
			p.boostCol = [3]float32{0.24, 0.96, 0.42}
			p.boostEm = math3d.Vec3{X: 0.48, Y: 2.35, Z: 0.76}
			p.edgeCol = [3]float32{1.0, 0.56, 0.10}
			p.edgeEm = math3d.Vec3{X: 2.45, Y: 1.12, Z: 0.16}
		}
	}
	return p
}

func mlncrBuildScene(opts mlncrOptions) (*scenemodel.Built, mlncrReport, error) {
	b := mlncrNewBuckets()
	rng := mlncrNewRNG(opts.Seed)

	switch opts.Style {
	case mlncrStyleStunt:
		mlncrBuildStunt(b, opts, rng)
	case mlncrStyleMotocross:
		mlncrBuildMotocross(b, opts, rng)
	case mlncrStyleSciFi:
		mlncrBuildSciFi(b, opts, rng)
	default:
		return nil, mlncrReport{}, fmt.Errorf("gen mesh launchramp: unknown style %q", opts.Style)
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

	pal := mlncrResolvePalette(opts.Style, opts.Material, opts.Lit)
	makeMat := func(name string, rgb [3]float32, rough, metal float32, emissive math3d.Vec3) scenemodel.Material {
		return scenemodel.Material{
			Name:        name,
			DoubleSided: name == "launchramp_hardware_metal", // seen from both sides
			BaseColor:   math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness:   rough,
			Metallic:    metal,
			Emissive:    emissive,
		}
	}

	type mlncrSpecMat struct {
		mesh *mlncrSubmesh
		mat  scenemodel.Material
	}
	specs := []mlncrSpecMat{
		{b.deck, makeMat("launchramp_deck", pal.deck, pal.deckR, pal.deckM, math3d.Vec3{})},
		{b.frame, makeMat("launchramp_truss_frame", pal.frame, pal.frameR, pal.frameM, math3d.Vec3{})},
		{b.guardrail, makeMat("launchramp_guardrail", pal.guardrail, pal.guardR, pal.guardM, math3d.Vec3{})},
		{b.chevron, makeMat("launchramp_chevron_stripe", pal.chevron, pal.chevronR, pal.chevronM, math3d.Vec3{})},
		{b.darkMetal, makeMat("launchramp_hardware_metal", pal.darkMetal, pal.darkR, pal.darkM, math3d.Vec3{})},
		{b.boostGlow, makeMat("launchramp_boost_chevron", pal.boostCol, 0.18, 0.08, pal.boostEm)},
		{b.edgeLight, makeMat("launchramp_runway_light", pal.edgeCol, 0.16, 0.06, pal.edgeEm)},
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
	node := scene3d.NewNode("launch_ramp")
	if err := root.AddChild(node); err != nil {
		return nil, mlncrReport{}, fmt.Errorf("gen mesh launchramp: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"launch_ramp": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "launch_ramp",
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

	rep := mlncrReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Length:      opts.Length,
		Width:       opts.Width,
		Height:      opts.Height,
		Curve:       opts.Curve,
		Guardrails:  opts.Guardrails,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mlncrCleanVec3(bMin),
		BoundsMax:   mlncrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlncrWriteGLB(outPath string, opts mlncrOptions) (mlncrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mlncrReport{}, errors.New("gen mesh launchramp: output path is required")
	}
	built, rep, err := mlncrBuildScene(opts)
	if err != nil {
		return mlncrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlncrReport{}, fmt.Errorf("gen mesh launchramp: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlncrReport{}, fmt.Errorf("gen mesh launchramp: mkdir: %w", err)
	}
	if err := mlncrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlncrReport{}, fmt.Errorf("gen mesh launchramp: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mlncrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshlaunchramp-*.tmp")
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

func mlncrCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
