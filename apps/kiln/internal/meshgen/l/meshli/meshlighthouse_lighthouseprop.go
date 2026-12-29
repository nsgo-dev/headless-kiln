package meshli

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
	mlghtStyleCoastal  = "coastal"
	mlghtStyleSkeletal = "skeletal"
	mlghtStyleScifi    = "scifi"

	mlghtMatClassic   = "classic"
	mlghtMatWeathered = "weathered"
	mlghtMatIron      = "iron"
	mlghtMatTitanium  = "titanium"
	mlghtMatGranite   = "granite"

	mlghtDefaultStyle      = mlghtStyleCoastal
	mlghtDefaultHeight     = 22.0
	mlghtDefaultBaseRadius = 3.2
	mlghtDefaultLit        = true
	mlghtDefaultSeed       = int64(1)

	mlghtMinHeight     = 8.0
	mlghtMaxHeight     = 80.0
	mlghtMinBaseRadius = 1.2
	mlghtMaxBaseRadius = 12.0
)

// mlghtCommand builds the glazed-coastal, skeletal and paneled-scifi styles of kiln gen mesh lighthouse, the models kiln gen mesh lighthouseprop made before it was merged into lighthouse.
var mlghtCommand = &clikit.Command{
	Name:   "meshlighthouse",
	Define: mlghtDefine,
}

type mlghtOptions struct {
	Style      string
	Height     float64
	BaseRadius float64
	Material   string
	Lit        bool
	Seed       int64
}

type mlghtReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Height      float64    `json:"height"`
	BaseRadius  float64    `json:"base_radius"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"has_emissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"bounds_min"`
	BoundsMax   [3]float64 `json:"bounds_max"`
}

type mlghtResult struct {
	clikit.Result
	mlghtReport
}

func mlghtValidStyle(s string) bool {
	switch s {
	case mlghtStyleCoastal, mlghtStyleSkeletal, mlghtStyleScifi:
		return true
	default:
		return false
	}
}

func mlghtValidMaterial(m string) bool {
	switch m {
	case mlghtMatClassic, mlghtMatWeathered, mlghtMatIron, mlghtMatTitanium, mlghtMatGranite:
		return true
	default:
		return false
	}
}

func mlghtDefaultMaterialForStyle(style string) string {
	switch style {
	case mlghtStyleSkeletal:
		return mlghtMatIron
	case mlghtStyleScifi:
		return mlghtMatTitanium
	default:
		return mlghtMatClassic
	}
}

func mlghtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		style      string
		height     float64
		baseRadius float64
		material   string
		lit        bool
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mlghtDefaultStyle, "lighthouse `style`: coastal, skeletal, or scifi")
	fs.Float64Var(&height, "height", mlghtDefaultHeight, "overall tower `height` in meters (8.0..80.0)")
	fs.Float64Var(&baseRadius, "base-radius", mlghtDefaultBaseRadius, "foundation plinth `radius` in meters (1.2..12.0)")
	fs.StringVar(&material, "material", "", "material `preset`: classic, weathered, iron, titanium, or granite (empty uses style default)")
	fs.BoolVar(&lit, "lit", mlghtDefaultLit, "illuminate the rotating Fresnel lens or laser beacon core")
	fs.Int64Var(&seed, "seed", mlghtDefaultSeed, "deterministic PRNG `seed` for lens angle and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh lighthouse takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh lighthouse needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mlghtValidStyle(styleNorm) {
			return clikit.Usagef("-style must be coastal, skeletal, or scifi, got %q", style)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if matNorm == "" {
			matNorm = mlghtDefaultMaterialForStyle(styleNorm)
		} else if !mlghtValidMaterial(matNorm) {
			return clikit.Usagef("-material must be classic, weathered, iron, titanium, or granite, got %q", material)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < mlghtMinHeight || height > mlghtMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mlghtMinHeight, mlghtMaxHeight, height)
		}
		if math.IsNaN(baseRadius) || math.IsInf(baseRadius, 0) || baseRadius < mlghtMinBaseRadius || baseRadius > mlghtMaxBaseRadius {
			return clikit.Usagef("-base-radius must be finite and in [%.1f, %.1f], got %v", mlghtMinBaseRadius, mlghtMaxBaseRadius, baseRadius)
		}

		opts := mlghtOptions{
			Style:      styleNorm,
			Height:     height,
			BaseRadius: baseRadius,
			Material:   matNorm,
			Lit:        lit,
			Seed:       seed,
		}

		rep, err := mlghtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlghtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshlighthouse"},
			mlghtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, height=%.2fm, base_radius=%.2fm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Height, rep.BaseRadius, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & 3D vector utilities
// -----------------------------------------------------------------------------

type mlghtRNG struct {
	state uint64
}

func mlghtNewRNG(seed int64) *mlghtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mlghtRNG{state: s}
}

func (r *mlghtRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mlghtRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mlghtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mlghtVec3 struct {
	x, y, z float64
}

func mlghtV(x, y, z float64) mlghtVec3          { return mlghtVec3{x: x, y: y, z: z} }
func mlghtAdd(a, b mlghtVec3) mlghtVec3         { return mlghtVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mlghtSub(a, b mlghtVec3) mlghtVec3         { return mlghtVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mlghtMul(a mlghtVec3, s float64) mlghtVec3 { return mlghtVec3{a.x * s, a.y * s, a.z * s} }
func mlghtDot(a, b mlghtVec3) float64           { return a.x*b.x + a.y*b.y + a.z*b.z }
func mlghtLen(a mlghtVec3) float64              { return math.Sqrt(mlghtDot(a, a)) }
func mlghtCross(a, b mlghtVec3) mlghtVec3 {
	return mlghtVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mlghtNorm(a mlghtVec3) mlghtVec3 {
	l := mlghtLen(a)
	if l < 1e-12 {
		return mlghtVec3{0, 1, 0}
	}
	return mlghtVec3{a.x / l, a.y / l, a.z / l}
}

func mlghtRotY(v mlghtVec3, rad float64) mlghtVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mlghtVec3{x: v.x*c + v.z*s, y: v.y, z: -v.x*s + v.z*c}
}

// -----------------------------------------------------------------------------
// Indexed submesh accumulator & procedural geometry primitives
// -----------------------------------------------------------------------------

type mlghtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mlghtSubmesh) addVertex(p, n mlghtVec3, u, v float64) uint32 {
	nn := mlghtNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mlghtSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mlghtSubmesh) addFlatQuad(p0, p1, p2, p3 mlghtVec3, u0, v0, u1, v1 float64) {
	n := mlghtCross(mlghtSub(p1, p0), mlghtSub(p2, p0))
	if mlghtLen(n) < 1e-12 {
		n = mlghtCross(mlghtSub(p2, p0), mlghtSub(p3, p0))
	}
	if mlghtLen(n) < 1e-12 {
		return
	}
	n = mlghtNorm(n)
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	if mlghtLen(mlghtCross(mlghtSub(p1, p0), mlghtSub(p2, p0))) > 1e-12 {
		m.addTri(i0, i1, i2)
	}
	if mlghtLen(mlghtCross(mlghtSub(p2, p0), mlghtSub(p3, p0))) > 1e-12 {
		m.addTri(i0, i2, i3)
	}
}

func (m *mlghtSubmesh) addBoxRotated(center, size mlghtVec3, rotY float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	xf := func(lx, ly, lz float64) mlghtVec3 {
		v := mlghtRotY(mlghtV(lx, ly, lz), rotY)
		return mlghtAdd(center, v)
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	m.addFlatQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +Z
	m.addFlatQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -Z
	m.addFlatQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +X
	m.addFlatQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -X
	m.addFlatQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +Y
	m.addFlatQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -Y
}

// addFrustum appends a vertical cylinder or tapered frustum centered on (cx, *, cz).
func (m *mlghtSubmesh) addFrustum(cx, cz, y0, y1, r0, r1 float64, segs int, angleOffset float64, capBot, capTop bool) {
	if segs < 3 || y1 <= y0+1e-7 {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	ny := dr / slopeLen
	nr := dy / slopeLen

	for i := 0; i < segs; i++ {
		a0 := angleOffset + 2*math.Pi*float64(i)/float64(segs)
		a1 := angleOffset + 2*math.Pi*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		b0 := mlghtV(cx+r0*c0, y0, cz+r0*s0)
		b1 := mlghtV(cx+r0*c1, y0, cz+r0*s1)
		t0 := mlghtV(cx+r1*c0, y1, cz+r1*s0)
		t1 := mlghtV(cx+r1*c1, y1, cz+r1*s1)

		n0 := mlghtNorm(mlghtV(c0*nr, ny, s0*nr))
		n1 := mlghtNorm(mlghtV(c1*nr, ny, s1*nr))

		if r0 > 1e-6 && r1 > 1e-6 {
			i0 := m.addVertex(b0, n0, u0, 0)
			i1 := m.addVertex(b1, n1, u1, 0)
			i2 := m.addVertex(t1, n1, u1, 1)
			i3 := m.addVertex(t0, n0, u0, 1)
			m.addTri(i0, i2, i1)
			m.addTri(i0, i3, i2)
		} else if r0 > 1e-6 {
			// Cone pointing up to apex.
			apex := mlghtV(cx, y1, cz)
			nMid := mlghtNorm(mlghtAdd(n0, n1))
			i0 := m.addVertex(b0, n0, u0, 0)
			i1 := m.addVertex(b1, n1, u1, 0)
			i2 := m.addVertex(apex, nMid, (u0+u1)*0.5, 1)
			m.addTri(i0, i2, i1)
		} else if r1 > 1e-6 {
			// Inverted cone from bottom apex.
			apex := mlghtV(cx, y0, cz)
			nMid := mlghtNorm(mlghtAdd(n0, n1))
			i0 := m.addVertex(apex, nMid, (u0+u1)*0.5, 0)
			i1 := m.addVertex(t1, n1, u1, 1)
			i2 := m.addVertex(t0, n0, u0, 1)
			m.addTri(i0, i2, i1)
		}
	}

	if capTop && r1 > 1e-6 {
		nTop := mlghtV(0, 1, 0)
		cIdx := m.addVertex(mlghtV(cx, y1, cz), nTop, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := angleOffset + 2*math.Pi*float64(i)/float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(mlghtV(cx+r1*c, y1, cz+r1*s), nTop, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[(i+1)%segs], ring[i])
		}
	}

	if capBot && r0 > 1e-6 {
		nBot := mlghtV(0, -1, 0)
		cIdx := m.addVertex(mlghtV(cx, y0, cz), nBot, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := angleOffset + 2*math.Pi*float64(i)/float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(mlghtV(cx+r0*c, y0, cz+r0*s), nBot, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[i], ring[(i+1)%segs])
		}
	}
}

// addAnnulus appends a hollow ring (extruded annular collar or parapet wall).
func (m *mlghtSubmesh) addAnnulus(cx, cz, y0, y1, rInner, rOuter float64, segs int, angleOffset float64) {
	if segs < 3 || y1 <= y0+1e-7 || rOuter <= rInner+1e-6 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := angleOffset + 2*math.Pi*float64(i)/float64(segs)
		a1 := angleOffset + 2*math.Pi*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		bo0 := mlghtV(cx+rOuter*c0, y0, cz+rOuter*s0)
		bo1 := mlghtV(cx+rOuter*c1, y0, cz+rOuter*s1)
		to0 := mlghtV(cx+rOuter*c0, y1, cz+rOuter*s0)
		to1 := mlghtV(cx+rOuter*c1, y1, cz+rOuter*s1)

		bi0 := mlghtV(cx+rInner*c0, y0, cz+rInner*s0)
		bi1 := mlghtV(cx+rInner*c1, y0, cz+rInner*s1)
		ti0 := mlghtV(cx+rInner*c0, y1, cz+rInner*s0)
		ti1 := mlghtV(cx+rInner*c1, y1, cz+rInner*s1)

		// Outer wall
		m.addFlatQuad(bo0, to0, to1, bo1, u0, 0, u1, 1)
		// Inner wall
		m.addFlatQuad(bi1, ti1, ti0, bi0, u0, 0, u1, 1)
		// Top rim
		m.addFlatQuad(ti0, ti1, to1, to0, u0, 0, u1, 1)
		// Bottom rim
		m.addFlatQuad(bo0, bo1, bi1, bi0, u0, 0, u1, 1)
	}
}

// addDome appends a hemisphere/cupola dome starting at baseY with radius r and height h.
func (m *mlghtSubmesh) addDome(cx, cz, baseY, r, h float64, segs, rings int) {
	if segs < 4 || rings < 2 || r <= 1e-6 || h <= 1e-6 {
		return
	}
	for ri := 0; ri < rings; ri++ {
		t0 := 0.5 * math.Pi * float64(ri) / float64(rings)
		t1 := 0.5 * math.Pi * float64(ri+1) / float64(rings)
		y0 := baseY + h*math.Sin(t0)
		y1 := baseY + h*math.Sin(t1)
		rad0 := r * math.Cos(t0)
		rad1 := r * math.Cos(t1)
		v0 := float64(ri) / float64(rings)
		v1 := float64(ri+1) / float64(rings)

		for si := 0; si < segs; si++ {
			a0 := 2 * math.Pi * float64(si) / float64(segs)
			a1 := 2 * math.Pi * float64(si+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			u0 := float64(si) / float64(segs)
			u1 := float64(si+1) / float64(segs)

			p00 := mlghtV(cx+rad0*c0, y0, cz+rad0*s0)
			p10 := mlghtV(cx+rad0*c1, y0, cz+rad0*s1)
			p01 := mlghtV(cx+rad1*c0, y1, cz+rad1*s0)
			p11 := mlghtV(cx+rad1*c1, y1, cz+rad1*s1)

			n00 := mlghtNorm(mlghtV(c0*math.Cos(t0)/r, math.Sin(t0)/h, s0*math.Cos(t0)/r))
			n10 := mlghtNorm(mlghtV(c1*math.Cos(t0)/r, math.Sin(t0)/h, s1*math.Cos(t0)/r))

			if ri < rings-1 {
				n01 := mlghtNorm(mlghtV(c0*math.Cos(t1)/r, math.Sin(t1)/h, s0*math.Cos(t1)/r))
				n11 := mlghtNorm(mlghtV(c1*math.Cos(t1)/r, math.Sin(t1)/h, s1*math.Cos(t1)/r))
				i0 := m.addVertex(p00, n00, u0, v0)
				i1 := m.addVertex(p10, n10, u1, v0)
				i2 := m.addVertex(p11, n11, u1, v1)
				i3 := m.addVertex(p01, n01, u0, v1)
				m.addTri(i0, i2, i1)
				m.addTri(i0, i3, i2)
			} else {
				apex := mlghtV(cx, baseY+h, cz)
				nApex := mlghtV(0, 1, 0)
				i0 := m.addVertex(p00, n00, u0, v0)
				i1 := m.addVertex(p10, n10, u1, v0)
				i2 := m.addVertex(apex, nApex, (u0+u1)*0.5, 1)
				m.addTri(i0, i2, i1)
			}
		}
	}
}

// addSphere appends a UV sphere centered at c with radius r.
func (m *mlghtSubmesh) addSphere(c mlghtVec3, r float64, segs, rings int) {
	if segs < 4 || rings < 3 || r <= 1e-6 {
		return
	}
	for ri := 0; ri < rings; ri++ {
		phi0 := -0.5*math.Pi + math.Pi*float64(ri)/float64(rings)
		phi1 := -0.5*math.Pi + math.Pi*float64(ri+1)/float64(rings)
		y0, rad0 := math.Sin(phi0)*r, math.Cos(phi0)*r
		y1, rad1 := math.Sin(phi1)*r, math.Cos(phi1)*r
		v0 := float64(ri) / float64(rings)
		v1 := float64(ri+1) / float64(rings)

		for si := 0; si < segs; si++ {
			a0 := 2 * math.Pi * float64(si) / float64(segs)
			a1 := 2 * math.Pi * float64(si+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			u0 := float64(si) / float64(segs)
			u1 := float64(si+1) / float64(segs)

			p00 := mlghtAdd(c, mlghtV(rad0*c0, y0, rad0*s0))
			p10 := mlghtAdd(c, mlghtV(rad0*c1, y0, rad0*s1))
			p01 := mlghtAdd(c, mlghtV(rad1*c0, y1, rad1*s0))
			p11 := mlghtAdd(c, mlghtV(rad1*c1, y1, rad1*s1))

			n00 := mlghtNorm(mlghtSub(p00, c))
			n10 := mlghtNorm(mlghtSub(p10, c))
			n01 := mlghtNorm(mlghtSub(p01, c))
			n11 := mlghtNorm(mlghtSub(p11, c))

			if ri > 0 {
				i0 := m.addVertex(p00, n00, u0, v0)
				i1 := m.addVertex(p10, n10, u1, v0)
				i2 := m.addVertex(p11, n11, u1, v1)
				m.addTri(i0, i2, i1)
			}
			if ri < rings-1 {
				i0 := m.addVertex(p00, n00, u0, v0)
				i2 := m.addVertex(p11, n11, u1, v1)
				i3 := m.addVertex(p01, n01, u0, v1)
				m.addTri(i0, i3, i2)
			}
		}
	}
}

// addTorus appends a horizontal torus ring centered at (cx, cy, cz).
func (m *mlghtSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 4 || majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	for i := 0; i < majSegs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(majSegs)
		a1 := 2 * math.Pi * float64(i+1) / float64(majSegs)
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)

		for j := 0; j < minSegs; j++ {
			b0 := 2 * math.Pi * float64(j) / float64(minSegs)
			b1 := 2 * math.Pi * float64(j+1) / float64(minSegs)
			cb0, sb0 := math.Cos(b0), math.Sin(b0)
			cb1, sb1 := math.Cos(b1), math.Sin(b1)
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)

			pt := func(ca, sa, cb, sb float64) (mlghtVec3, mlghtVec3) {
				rr := majorR + minorR*cb
				p := mlghtV(cx+rr*ca, cy+minorR*sb, cz+rr*sa)
				n := mlghtNorm(mlghtV(cb*ca, sb, cb*sa))
				return p, n
			}
			p00, n00 := pt(ca0, sa0, cb0, sb0)
			p10, n10 := pt(ca1, sa1, cb0, sb0)
			p11, n11 := pt(ca1, sa1, cb1, sb1)
			p01, n01 := pt(ca0, sa0, cb1, sb1)

			i0 := m.addVertex(p00, n00, u0, v0)
			i1 := m.addVertex(p10, n10, u1, v0)
			i2 := m.addVertex(p11, n11, u1, v1)
			i3 := m.addVertex(p01, n01, u0, v1)
			m.addTri(i0, i2, i1)
			m.addTri(i0, i3, i2)
		}
	}
}

// addStrut appends a cylindrical or polygonal strut connecting p0 to p1 with radius r.
func (m *mlghtSubmesh) addStrut(p0, p1 mlghtVec3, r float64, segs int) {
	axis := mlghtSub(p1, p0)
	length := mlghtLen(axis)
	if length < 1e-6 || r <= 1e-6 || segs < 3 {
		return
	}
	dir := mlghtMul(axis, 1.0/length)
	ref := mlghtV(0, 1, 0)
	if math.Abs(mlghtDot(dir, ref)) > 0.92 {
		ref = mlghtV(1, 0, 0)
	}
	uAxis := mlghtNorm(mlghtCross(ref, dir))
	vAxis := mlghtNorm(mlghtCross(dir, uAxis))

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		off0 := mlghtAdd(mlghtMul(uAxis, math.Cos(a0)*r), mlghtMul(vAxis, math.Sin(a0)*r))
		off1 := mlghtAdd(mlghtMul(uAxis, math.Cos(a1)*r), mlghtMul(vAxis, math.Sin(a1)*r))

		n0 := mlghtNorm(off0)
		n1 := mlghtNorm(off1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i0 := m.addVertex(mlghtAdd(p0, off0), n0, u0, 0)
		i1 := m.addVertex(mlghtAdd(p0, off1), n1, u1, 0)
		i2 := m.addVertex(mlghtAdd(p1, off1), n1, u1, 1)
		i3 := m.addVertex(mlghtAdd(p1, off0), n0, u0, 1)
		m.addTri(i0, i2, i1)
		m.addTri(i0, i3, i2)
	}
}

// -----------------------------------------------------------------------------
// Material slots & PBR presets
// -----------------------------------------------------------------------------

type mlghtMatSlots struct {
	plinth  *mlghtSubmesh
	primary *mlghtSubmesh
	stripe  *mlghtSubmesh
	trim    *mlghtSubmesh
	iron    *mlghtSubmesh
	door    *mlghtSubmesh
	glass   *mlghtSubmesh
	dome    *mlghtSubmesh
	beacon  *mlghtSubmesh
}

func mlghtNewMatSlots() *mlghtMatSlots {
	return &mlghtMatSlots{
		plinth:  &mlghtSubmesh{},
		primary: &mlghtSubmesh{},
		stripe:  &mlghtSubmesh{},
		trim:    &mlghtSubmesh{},
		iron:    &mlghtSubmesh{},
		door:    &mlghtSubmesh{},
		glass:   &mlghtSubmesh{},
		dome:    &mlghtSubmesh{},
		beacon:  &mlghtSubmesh{},
	}
}

func (s *mlghtMatSlots) all() []*mlghtSubmesh {
	return []*mlghtSubmesh{
		s.plinth,
		s.primary,
		s.stripe,
		s.trim,
		s.iron,
		s.door,
		s.glass,
		s.dome,
		s.beacon,
	}
}

func mlghtMaterialPalette(style, preset string, lit bool) []scenemodel.Material {
	plinth := scenemodel.Material{
		Name:      "lighthouse_plinth",
		BaseColor: math3d.Vec4{X: 0.44, Y: 0.43, Z: 0.41, W: 1.0},
		Metallic:  0.02,
		Roughness: 0.90,
	}
	primary := scenemodel.Material{
		Name:      "lighthouse_primary",
		BaseColor: math3d.Vec4{X: 0.90, Y: 0.89, Z: 0.85, W: 1.0},
		Metallic:  0.02,
		Roughness: 0.78,
	}
	stripe := scenemodel.Material{
		Name:      "lighthouse_stripe",
		BaseColor: math3d.Vec4{X: 0.68, Y: 0.14, Z: 0.12, W: 1.0},
		Metallic:  0.04,
		Roughness: 0.72,
	}
	trim := scenemodel.Material{
		Name:      "lighthouse_trim",
		BaseColor: math3d.Vec4{X: 0.56, Y: 0.55, Z: 0.52, W: 1.0},
		Metallic:  0.05,
		Roughness: 0.80,
	}
	iron := scenemodel.Material{
		Name:      "lighthouse_iron",
		BaseColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.16, W: 1.0},
		Metallic:  0.84,
		Roughness: 0.42,
	}
	door := scenemodel.Material{
		Name:      "lighthouse_door",
		BaseColor: math3d.Vec4{X: 0.30, Y: 0.18, Z: 0.11, W: 1.0},
		Metallic:  0.06,
		Roughness: 0.74,
	}
	glass := scenemodel.Material{
		Name:      "lighthouse_glass",
		BaseColor: math3d.Vec4{X: 0.56, Y: 0.72, Z: 0.78, W: 1.0},
		Metallic:  0.12,
		Roughness: 0.08,
	}
	dome := scenemodel.Material{
		Name:      "lighthouse_dome",
		BaseColor: math3d.Vec4{X: 0.24, Y: 0.44, Z: 0.38, W: 1.0},
		Metallic:  0.72,
		Roughness: 0.38,
	}

	switch preset {
	case mlghtMatWeathered:
		plinth.BaseColor = math3d.Vec4{X: 0.35, Y: 0.37, Z: 0.33, W: 1.0}
		primary.BaseColor = math3d.Vec4{X: 0.76, Y: 0.73, Z: 0.66, W: 1.0}
		primary.Roughness = 0.88
		stripe.BaseColor = math3d.Vec4{X: 0.52, Y: 0.20, Z: 0.16, W: 1.0}
		stripe.Roughness = 0.86
		iron.BaseColor = math3d.Vec4{X: 0.28, Y: 0.18, Z: 0.13, W: 1.0}
		iron.Metallic = 0.62
		iron.Roughness = 0.68
		dome.BaseColor = math3d.Vec4{X: 0.28, Y: 0.50, Z: 0.43, W: 1.0}
		dome.Metallic = 0.48
		dome.Roughness = 0.54
	case mlghtMatIron:
		plinth.BaseColor = math3d.Vec4{X: 0.36, Y: 0.37, Z: 0.38, W: 1.0}
		primary.BaseColor = math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.27, W: 1.0}
		primary.Metallic = 0.80
		primary.Roughness = 0.46
		stripe.BaseColor = math3d.Vec4{X: 0.58, Y: 0.16, Z: 0.14, W: 1.0}
		stripe.Metallic = 0.35
		stripe.Roughness = 0.50
		trim.BaseColor = math3d.Vec4{X: 0.64, Y: 0.50, Z: 0.24, W: 1.0}
		trim.Metallic = 0.85
		trim.Roughness = 0.32
		door.BaseColor = math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.22, W: 1.0}
		door.Metallic = 0.75
		door.Roughness = 0.48
		dome.BaseColor = math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.20, W: 1.0}
		dome.Metallic = 0.86
		dome.Roughness = 0.36
	case mlghtMatTitanium:
		plinth.BaseColor = math3d.Vec4{X: 0.26, Y: 0.28, Z: 0.31, W: 1.0}
		plinth.Metallic = 0.30
		plinth.Roughness = 0.62
		primary.BaseColor = math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.85, W: 1.0}
		primary.Metallic = 0.68
		primary.Roughness = 0.30
		stripe.BaseColor = math3d.Vec4{X: 0.15, Y: 0.18, Z: 0.22, W: 1.0}
		stripe.Metallic = 0.74
		stripe.Roughness = 0.34
		trim.BaseColor = math3d.Vec4{X: 0.48, Y: 0.52, Z: 0.58, W: 1.0}
		trim.Metallic = 0.82
		trim.Roughness = 0.26
		iron.BaseColor = math3d.Vec4{X: 0.11, Y: 0.13, Z: 0.16, W: 1.0}
		iron.Metallic = 0.88
		iron.Roughness = 0.28
		door.BaseColor = math3d.Vec4{X: 0.22, Y: 0.25, Z: 0.29, W: 1.0}
		door.Metallic = 0.78
		door.Roughness = 0.34
		glass.BaseColor = math3d.Vec4{X: 0.26, Y: 0.56, Z: 0.68, W: 1.0}
		glass.Metallic = 0.18
		glass.Roughness = 0.06
		dome.BaseColor = math3d.Vec4{X: 0.62, Y: 0.66, Z: 0.72, W: 1.0}
		dome.Metallic = 0.86
		dome.Roughness = 0.24
	case mlghtMatGranite:
		plinth.BaseColor = math3d.Vec4{X: 0.34, Y: 0.34, Z: 0.35, W: 1.0}
		primary.BaseColor = math3d.Vec4{X: 0.50, Y: 0.49, Z: 0.47, W: 1.0}
		primary.Roughness = 0.86
		stripe.BaseColor = math3d.Vec4{X: 0.38, Y: 0.38, Z: 0.39, W: 1.0}
		stripe.Roughness = 0.88
		trim.BaseColor = math3d.Vec4{X: 0.28, Y: 0.29, Z: 0.31, W: 1.0}
		dome.BaseColor = math3d.Vec4{X: 0.36, Y: 0.27, Z: 0.18, W: 1.0}
		dome.Metallic = 0.78
		dome.Roughness = 0.36
	}

	beaconBase := math3d.Vec4{X: 0.88, Y: 0.82, Z: 0.62, W: 1.0}
	beaconEmit := math3d.Vec3{}
	if style == mlghtStyleScifi {
		beaconBase = math3d.Vec4{X: 0.40, Y: 0.86, Z: 0.96, W: 1.0}
		if lit {
			beaconEmit = math3d.Vec3{X: 0.45, Y: 1.85, Z: 2.40}
		}
	} else if lit {
		beaconBase = math3d.Vec4{X: 1.0, Y: 0.94, Z: 0.72, W: 1.0}
		beaconEmit = math3d.Vec3{X: 2.35, Y: 1.80, Z: 0.75}
	}

	beacon := scenemodel.Material{
		Name:      "lighthouse_beacon",
		BaseColor: beaconBase,
		Emissive:  beaconEmit,
		Metallic:  0.10,
		Roughness: 0.12,
	}

	return []scenemodel.Material{
		plinth,
		primary,
		stripe,
		trim,
		iron,
		door,
		glass,
		dome,
		beacon,
	}
}

// -----------------------------------------------------------------------------
// Shared architectural components
// -----------------------------------------------------------------------------

// mlghtAddArchedDoorway builds a recessed arched doorway with stone/steel surround, keystone, and steps on +Z.
func mlghtAddArchedDoorway(slots *mlghtMatSlots, baseY, wallR, doorW, doorH float64, armored bool) {
	depth := math.Max(0.32, wallR*0.14)
	frontZ := wallR + depth*0.25

	// Entry steps leading up to the threshold.
	stepCount := 3
	stepH := math.Max(0.14, baseY*0.12)
	if stepH*float64(stepCount) > baseY*0.65 {
		stepH = (baseY * 0.65) / float64(stepCount)
	}
	for i := 0; i < stepCount; i++ {
		sy := baseY - float64(i+1)*stepH
		if sy < 0 {
			sy = 0
		}
		sw := doorW * (1.28 + float64(i)*0.16)
		sd := 0.34 + float64(i)*0.28
		slots.plinth.addBoxRotated(mlghtV(0, sy+stepH*0.5, frontZ+sd*0.5), mlghtV(sw, stepH, sd), 0)
	}

	// Side jambs framing the recessed opening.
	jambW := doorW * 0.16
	straightH := doorH * 0.70
	slots.trim.addBoxRotated(mlghtV(-(doorW*0.5+jambW*0.5), baseY+straightH*0.5, frontZ-depth*0.1), mlghtV(jambW, straightH, depth*1.15), 0)
	slots.trim.addBoxRotated(mlghtV(doorW*0.5+jambW*0.5, baseY+straightH*0.5, frontZ-depth*0.1), mlghtV(jambW, straightH, depth*1.15), 0)

	// Threshold sill.
	slots.trim.addBoxRotated(mlghtV(0, baseY+0.06, frontZ+0.04), mlghtV(doorW+jambW*2.4, 0.12, depth*1.25), 0)

	// Semicircular or chamfered arch voussoirs over the doorway.
	archCenterY := baseY + straightH
	archR := doorW*0.5 + jambW*0.5
	voussoirs := 9
	if armored {
		voussoirs = 5
	}
	for i := 0; i < voussoirs; i++ {
		t := (float64(i) + 0.5) / float64(voussoirs)
		ang := math.Pi * t
		vx := math.Cos(ang) * archR
		vy := archCenterY + math.Sin(ang)*archR
		vw := (math.Pi * archR / float64(voussoirs)) * 1.08
		vh := jambW * 1.12
		if i == voussoirs/2 {
			vh *= 1.32 // prominent keystone
		}
		// Place block aligned tangent to the arch.
		slots.trim.addBoxRotated(mlghtV(vx, vy, frontZ-depth*0.05), mlghtV(vw, vh, depth*1.22), 0)
	}

	// Recessed door leaf.
	recessZ := frontZ - depth*0.35
	slots.door.addBoxRotated(mlghtV(0, baseY+straightH*0.5, recessZ), mlghtV(doorW*0.96, straightH*0.98, depth*0.26), 0)
	// Arched transom tympanum above the rectangular leaf.
	slots.door.addFrustum(0, recessZ, archCenterY-0.02, archCenterY+doorW*0.44, doorW*0.44, doorW*0.12, 12, 0, true, true)

	// Door hardware: iron hinges/straps or armored locking bar, plus handle.
	strapCount := 2
	for i := 0; i < strapCount; i++ {
		hy := baseY + straightH*(0.24+0.48*float64(i))
		slots.iron.addBoxRotated(mlghtV(0, hy, recessZ+depth*0.15), mlghtV(doorW*0.86, 0.08, 0.05), 0)
	}
	slots.iron.addBoxRotated(mlghtV(doorW*0.32, baseY+straightH*0.48, recessZ+depth*0.19), mlghtV(0.08, 0.24, 0.08), 0)

	// Small recessed transom window in upper door.
	slots.glass.addBoxRotated(mlghtV(0, baseY+straightH*0.76, recessZ+depth*0.14), mlghtV(doorW*0.36, straightH*0.20, 0.04), 0)
}

// mlghtAddPortholeWindow adds a recessed circular or rectangular porthole window on the tower exterior.
func mlghtAddPortholeWindow(slots *mlghtMatSlots, y, wallR, angle, winR float64, scifi bool) {
	dirX, dirZ := math.Cos(angle), math.Sin(angle)
	cx := dirX * (wallR + winR*0.08)
	cz := dirZ * (wallR + winR*0.08)
	rotY := math.Atan2(dirX, dirZ)

	if scifi {
		// Armored beveled viewport frame with recessed glass.
		slots.trim.addBoxRotated(mlghtV(cx, y, cz), mlghtV(winR*2.3, winR*1.5, winR*0.55), rotY)
		gX := dirX * (wallR + winR*0.24)
		gZ := dirZ * (wallR + winR*0.24)
		slots.glass.addBoxRotated(mlghtV(gX, y, gZ), mlghtV(winR*1.75, winR*0.95, winR*0.28), rotY)
		// Horizontal visor bar.
		bX := dirX * (wallR + winR*0.34)
		bZ := dirZ * (wallR + winR*0.34)
		slots.iron.addBoxRotated(mlghtV(bX, y, bZ), mlghtV(winR*1.9, winR*0.14, winR*0.14), rotY)
		return
	}

	// Recessed circular brass/stone porthole ring built from radial segments around local +Z.
	segs := 12
	rimOuter := winR * 1.24
	rimInner := winR * 0.86
	depth := winR * 0.42
	for i := 0; i < segs; i++ {
		a := 2 * math.Pi * float64(i) / float64(segs)
		lx := math.Cos(a) * (rimOuter + rimInner) * 0.5
		ly := math.Sin(a) * (rimOuter + rimInner) * 0.5
		worldOff := mlghtRotY(mlghtV(lx, ly, 0), rotY)
		segW := 2 * math.Pi * rimOuter / float64(segs) * 1.15
		slots.trim.addBoxRotated(mlghtAdd(mlghtV(cx, y, cz), worldOff), mlghtV(segW, rimOuter-rimInner, depth), rotY)
	}
	// Recessed glass pane inside the porthole.
	gX := dirX * (wallR + winR*0.12)
	gZ := dirZ * (wallR + winR*0.12)
	slots.glass.addBoxRotated(mlghtV(gX, y, gZ), mlghtV(rimInner*1.65, rimInner*1.65, winR*0.18), rotY)
	// Cross mullion bars over the porthole glass.
	mX := dirX * (wallR + winR*0.24)
	mZ := dirZ * (wallR + winR*0.24)
	slots.iron.addBoxRotated(mlghtV(mX, y, mZ), mlghtV(rimInner*1.7, winR*0.12, winR*0.10), rotY)
	slots.iron.addBoxRotated(mlghtV(mX, y, mZ), mlghtV(winR*0.12, rimInner*1.7, winR*0.10), rotY)
}

// mlghtAddGalleryDeck builds the cantilevered gallery deck, supporting brackets/corbels, and perimeter iron railings.
func mlghtAddGalleryDeck(slots *mlghtMatSlots, deckY, shaftR, deckR float64, segs int, style string) {
	deckThick := math.Max(0.24, deckR*0.12)
	corbelH := math.Max(0.45, (deckR-shaftR)*1.15)

	// Supporting corbel ring and radial cantilever brackets underneath the deck.
	slots.trim.addFrustum(0, 0, deckY-corbelH, deckY-deckThick*0.5, shaftR*0.99, deckR*0.94, segs, 0, true, true)
	bracketCount := segs
	if bracketCount > 16 {
		bracketCount = 16
	}
	for i := 0; i < bracketCount; i++ {
		a := 2 * math.Pi * float64(i) / float64(bracketCount)
		c, s := math.Cos(a), math.Sin(a)
		pBot := mlghtV(c*shaftR*0.96, deckY-corbelH*1.05, s*shaftR*0.96)
		pTop := mlghtV(c*deckR*0.92, deckY-deckThick*0.35, s*deckR*0.92)
		slots.iron.addStrut(pBot, pTop, math.Max(0.055, deckR*0.025), 6)
	}

	// Main gallery walkway slab and raised curb lip.
	slots.trim.addFrustum(0, 0, deckY-deckThick*0.5, deckY+deckThick*0.5, deckR, deckR, segs, 0, true, true)
	slots.plinth.addAnnulus(0, 0, deckY+deckThick*0.5, deckY+deckThick*0.72, deckR*0.86, deckR*0.98, segs, 0)

	// Perimeter iron railings: stanchion posts, top handrail, mid-rail, and lower kick-rail.
	railH := math.Max(1.02, math.Min(1.25, deckR*0.42))
	railR := deckR * 0.94
	postR := math.Max(0.032, deckR*0.015)
	postCount := segs
	if style == mlghtStyleScifi {
		postCount = 12
	}
	railTopY := deckY + deckThick*0.5 + railH
	railMidY := deckY + deckThick*0.5 + railH*0.52
	railBotY := deckY + deckThick*0.5 + railH*0.18

	for i := 0; i < postCount; i++ {
		a := 2 * math.Pi * float64(i) / float64(postCount)
		px, pz := math.Cos(a)*railR, math.Sin(a)*railR
		slots.iron.addFrustum(px, pz, deckY+deckThick*0.5, railTopY, postR, postR*0.85, 6, 0, false, true)
		if style != mlghtStyleScifi {
			// Decorative finial knob atop each stanchion.
			slots.iron.addSphere(mlghtV(px, railTopY+postR*1.1, pz), postR*1.45, 6, 4)
		}
	}

	slots.iron.addTorus(0, railTopY, 0, railR, postR*1.25, postCount*2, 6)
	slots.iron.addTorus(0, railMidY, 0, railR, postR*0.85, postCount*2, 6)
	slots.iron.addTorus(0, railBotY, 0, railR, postR*0.75, postCount*2, 6)

	// Sci-fi style adds four corner comms/navigation sensor masts on the gallery perimeter.
	if style == mlghtStyleScifi {
		for i := 0; i < 4; i++ {
			a := math.Pi*0.25 + 0.5*math.Pi*float64(i)
			px, pz := math.Cos(a)*railR*1.04, math.Sin(a)*railR*1.04
			mastH := railH * 1.45
			slots.iron.addFrustum(px, pz, deckY+deckThick*0.5, deckY+deckThick*0.5+mastH, postR*1.3, postR*0.45, 6, 0, true, true)
			slots.beacon.addSphere(mlghtV(px, deckY+deckThick*0.5+mastH+postR*1.4, pz), postR*1.8, 8, 6)
		}
	}
}

// mlghtAddLanternAndCupola builds the glazed lantern room, rotating Fresnel/laser core, cupola dome, and lightning rod.
func mlghtAddLanternAndCupola(slots *mlghtMatSlots, baseY, lanternR, lanternH, cupolaH, finialH, lensAngle float64, style string) {
	segs := 16
	if style == mlghtStyleScifi {
		segs = 12
	}

	// Lower service parapet (murette) below the glazing.
	muretteH := lanternH * 0.24
	slots.trim.addFrustum(0, 0, baseY, baseY+muretteH, lanternR*1.03, lanternR*1.01, segs, 0, true, true)
	slots.iron.addTorus(0, baseY+muretteH, 0, lanternR*1.02, lanternR*0.04, segs, 6)

	// Glazed lantern drum.
	glassY0 := baseY + muretteH
	glassY1 := baseY + lanternH
	glassR := lanternR * 0.94
	slots.glass.addFrustum(0, 0, glassY0, glassY1, glassR, glassR, segs, 0, false, false)

	// Vertical iron mullions (astragals) and diagonal storm glazing bars.
	mullionCount := 12
	if style == mlghtStyleScifi {
		mullionCount = 8
	}
	mullionR := math.Max(0.035, lanternR*0.028)
	for i := 0; i < mullionCount; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(mullionCount)
		a1 := 2 * math.Pi * float64(i+1) / float64(mullionCount)
		x0, z0 := math.Cos(a0)*lanternR*0.97, math.Sin(a0)*lanternR*0.97
		x1, z1 := math.Cos(a1)*lanternR*0.97, math.Sin(a1)*lanternR*0.97
		slots.iron.addStrut(mlghtV(x0, glassY0, z0), mlghtV(x0, glassY1, z0), mullionR, 6)
		if style != mlghtStyleScifi {
			// Helical astragal cross-bar classic to coastal lantern rooms.
			slots.iron.addStrut(mlghtV(x0, glassY0, z0), mlghtV(x1, glassY1, z1), mullionR*0.58, 5)
		}
	}
	// Upper lantern cornice ring.
	slots.iron.addFrustum(0, 0, glassY1-lanternH*0.06, glassY1+lanternH*0.06, lanternR*1.08, lanternR*1.12, segs, 0, true, true)

	// Rotating Fresnel lens or sci-fi laser-beacon core inside the lantern room.
	lensCenterY := (glassY0 + glassY1) * 0.5
	lensR := lanternR * 0.54
	lensH := (glassY1 - glassY0) * 0.68

	// Pedestal & clockwork/servo turntable beneath the lens.
	slots.iron.addFrustum(0, 0, baseY+muretteH*0.4, lensCenterY-lensH*0.5, lensR*0.72, lensR*0.58, 12, 0, true, true)
	slots.dome.addTorus(0, lensCenterY-lensH*0.5, 0, lensR*0.68, lensR*0.08, 16, 6)

	if style == mlghtStyleScifi {
		// High-energy laser-beacon emitter column with concentric plasma/optical rings and twin directional projectors.
		slots.beacon.addFrustum(0, 0, lensCenterY-lensH*0.46, lensCenterY+lensH*0.46, lensR*0.42, lensR*0.42, 12, lensAngle, true, true)
		for ri := -2; ri <= 2; ri++ {
			ry := lensCenterY + float64(ri)*lensH*0.18
			slots.dome.addTorus(0, ry, 0, lensR*0.64, lensR*0.06, 16, 6)
		}
		// Twin rotating laser aperture hoods.
		for k := 0; k < 2; k++ {
			ang := lensAngle + math.Pi*float64(k)
			hx, hz := math.Cos(ang)*lensR*0.62, math.Sin(ang)*lensR*0.62
			slots.iron.addBoxRotated(mlghtV(hx, lensCenterY, hz), mlghtV(lensR*0.44, lensH*0.48, lensR*0.48), math.Atan2(hx, hz))
			bx, bz := math.Cos(ang)*lensR*0.84, math.Sin(ang)*lensR*0.84
			slots.beacon.addSphere(mlghtV(bx, lensCenterY, bz), lensR*0.24, 10, 6)
		}
	} else {
		// Classic catadioptric Fresnel lens drum: glowing crystal core, concentric stepped glass rings, and bull's-eye faces.
		slots.beacon.addFrustum(0, 0, lensCenterY-lensH*0.46, lensCenterY+lensH*0.46, lensR*0.64, lensR*0.64, 16, lensAngle, true, true)
		for ri := -2; ri <= 2; ri++ {
			ry := lensCenterY + float64(ri)*lensH*0.17
			ringR := lensR * (0.76 - 0.04*math.Abs(float64(ri)))
			slots.beacon.addTorus(0, ry, 0, ringR, lensR*0.075, 16, 6)
		}
		// Four rotating brass-framed bull's-eye optic panels.
		for k := 0; k < 4; k++ {
			ang := lensAngle + 0.5*math.Pi*float64(k)
			px, pz := math.Cos(ang)*lensR*0.78, math.Sin(ang)*lensR*0.78
			slots.dome.addBoxRotated(mlghtV(px, lensCenterY, pz), mlghtV(lensR*0.42, lensH*0.62, lensR*0.08), math.Atan2(px, pz))
			bx, bz := math.Cos(ang)*lensR*0.83, math.Sin(ang)*lensR*0.83
			slots.beacon.addSphere(mlghtV(bx, lensCenterY, bz), lensR*0.22, 10, 6)
		}
		// Vertical brass lens ribs.
		for k := 0; k < 8; k++ {
			ang := lensAngle + 0.25*math.Pi*float64(k)
			rx, rz := math.Cos(ang)*lensR*0.75, math.Sin(ang)*lensR*0.75
			slots.dome.addStrut(mlghtV(rx, lensCenterY-lensH*0.48, rz), mlghtV(rx, lensCenterY+lensH*0.48, rz), lensR*0.045, 5)
		}
	}

	// Cupola dome roof.
	domeBaseY := glassY1 + lanternH*0.06
	if style == mlghtStyleScifi {
		// Stepped faceted radome with phased-array collar.
		slots.dome.addFrustum(0, 0, domeBaseY, domeBaseY+cupolaH*0.45, lanternR*1.08, lanternR*0.78, 12, 0, true, true)
		slots.iron.addTorus(0, domeBaseY+cupolaH*0.45, 0, lanternR*0.80, lanternR*0.05, 16, 6)
		slots.dome.addDome(0, 0, domeBaseY+cupolaH*0.45, lanternR*0.74, cupolaH*0.55, 12, 6)
	} else {
		slots.dome.addDome(0, 0, domeBaseY, lanternR*1.08, cupolaH, segs, 8)
		// Raised standing-seam cupola ribs.
		for i := 0; i < 8; i++ {
			a := 2 * math.Pi * float64(i) / 8.0
			p0 := mlghtV(math.Cos(a)*lanternR*1.07, domeBaseY, math.Sin(a)*lanternR*1.07)
			p1 := mlghtV(math.Cos(a)*lanternR*0.62, domeBaseY+cupolaH*0.82, math.Sin(a)*lanternR*0.62)
			slots.iron.addStrut(p0, p1, lanternR*0.03, 5)
		}
	}

	// Ventilator ball & lightning rod finial spire.
	apexY := domeBaseY + cupolaH
	ballR := math.Max(0.14, lanternR*0.18)
	slots.dome.addFrustum(0, 0, apexY-ballR*0.3, apexY+ballR*0.7, ballR*0.65, ballR*0.45, 10, 0, true, true)
	slots.dome.addSphere(mlghtV(0, apexY+ballR*1.25, 0), ballR, 12, 8)

	rodBaseY := apexY + ballR*2.0
	rodTopY := apexY + finialH
	if rodTopY <= rodBaseY+0.25 {
		rodTopY = rodBaseY + 0.25
	}
	rodR := math.Max(0.025, lanternR*0.032)
	slots.iron.addFrustum(0, 0, rodBaseY, rodTopY, rodR, rodR*0.18, 8, 0, true, true)

	// Cross-arm weathervane / lightning arrestor prongs near the spire tip.
	armY := rodBaseY + (rodTopY-rodBaseY)*0.55
	armSpan := math.Max(0.32, lanternR*0.42)
	slots.iron.addBoxRotated(mlghtV(0, armY, 0), mlghtV(armSpan, rodR*1.1, rodR*1.1), 0)
	slots.iron.addBoxRotated(mlghtV(0, armY, 0), mlghtV(rodR*1.1, rodR*1.1, armSpan), 0)
}

// -----------------------------------------------------------------------------
// Style builders
// -----------------------------------------------------------------------------

func mlghtBuildCoastal(slots *mlghtMatSlots, opts mlghtOptions, rng *mlghtRNG) {
	H := opts.Height
	R := opts.BaseRadius

	plinthH := H * 0.14
	shaftH := H * 0.56
	lanternH := H * 0.14
	cupolaH := H * 0.08
	finialH := H * 0.08

	// Stepped octagonal masonry foundation plinth.
	slots.plinth.addFrustum(0, 0, 0, plinthH*0.58, R*1.12, R*1.04, 8, math.Pi/8.0, true, true)
	slots.plinth.addFrustum(0, 0, plinthH*0.58, plinthH, R*1.02, R*0.95, 16, 0, true, true)
	slots.trim.addFrustum(0, 0, plinthH-0.14, plinthH+0.08, R*0.98, R*0.96, 16, 0, true, true)

	// Tapered cylindrical masonry tower shaft in alternating white & red horizontal bands.
	shaftBaseR := R * 0.88
	shaftTopR := R * 0.54
	bands := 5
	for b := 0; b < bands; b++ {
		t0 := float64(b) / float64(bands)
		t1 := float64(b+1) / float64(bands)
		y0 := plinthH + t0*shaftH
		y1 := plinthH + t1*shaftH
		r0 := shaftBaseR + (shaftTopR-shaftBaseR)*t0
		r1 := shaftBaseR + (shaftTopR-shaftBaseR)*t1
		target := slots.primary
		if b%2 == 1 {
			target = slots.stripe
		}
		target.addFrustum(0, 0, y0, y1, r0, r1, 24, 0, b == 0, b == bands-1)
	}

	// Decorative masonry stringcourse ring near upper shaft.
	ringY := plinthH + shaftH*0.86
	ringR := shaftBaseR + (shaftTopR-shaftBaseR)*0.86
	slots.trim.addTorus(0, ringY, 0, ringR*1.01, math.Max(0.06, R*0.028), 24, 6)

	// Arched doorway on the +Z face at the top of the plinth step.
	doorW := math.Min(R*0.56, 1.55)
	doorH := math.Min(H*0.14, 2.85)
	mlghtAddArchedDoorway(slots, plinthH*0.58, shaftBaseR*0.98, doorW, doorH, false)

	// Recessed porthole windows spiralling up the masonry shaft.
	winCount := 4
	winAngleStart := rng.rangeF(0.35, 0.95)
	for i := 0; i < winCount; i++ {
		frac := 0.24 + float64(i)*0.19
		wy := plinthH + shaftH*frac
		wr := shaftBaseR + (shaftTopR-shaftBaseR)*frac
		ang := winAngleStart + float64(i)*1.35
		mlghtAddPortholeWindow(slots, wy, wr, ang, math.Max(0.20, R*0.095), false)
	}

	// Cantilevered gallery deck, watchroom collar, glazed lantern room, cupola & finial.
	deckY := plinthH + shaftH
	deckR := shaftTopR * 1.44
	mlghtAddGalleryDeck(slots, deckY, shaftTopR, deckR, 20, mlghtStyleCoastal)

	lensAngle := rng.rangeF(0, 2*math.Pi)
	mlghtAddLanternAndCupola(slots, deckY+math.Max(0.12, deckR*0.06), shaftTopR*0.86, lanternH, cupolaH, finialH, lensAngle, mlghtStyleCoastal)
}

func mlghtBuildSkeletal(slots *mlghtMatSlots, opts mlghtOptions, rng *mlghtRNG) {
	H := opts.Height
	R := opts.BaseRadius

	plinthH := H * 0.13
	shaftH := H * 0.57
	lanternH := H * 0.14
	cupolaH := H * 0.08
	finialH := H * 0.08

	legs := 6
	legR := math.Max(0.11, R*0.055)
	braceR := legR * 0.56
	botRingR := R * 0.92
	topRingR := R * 0.54
	deckY := plinthH + shaftH

	// Octagonal stone/concrete foundation plinth with individual screw-pile footings.
	slots.plinth.addFrustum(0, 0, 0, plinthH*0.65, R*1.12, R*1.04, 8, math.Pi/8.0, true, true)
	slots.plinth.addFrustum(0, 0, plinthH*0.65, plinthH, R*0.76, R*0.68, 12, 0, true, true)
	for i := 0; i < legs; i++ {
		a := 2 * math.Pi * float64(i) / float64(legs)
		px, pz := math.Cos(a)*botRingR, math.Sin(a)*botRingR
		slots.plinth.addFrustum(px, pz, 0, plinthH*1.10, legR*2.4, legR*1.8, 8, 0, true, true)
		slots.iron.addFrustum(px, pz, plinthH*1.10, plinthH*1.25, legR*1.6, legR*1.3, 8, 0, true, true)
	}

	// Central enclosed cast-iron stair cylinder rising inside the skeletal frame.
	coreBotR := R * 0.42
	coreTopR := R * 0.34
	slots.primary.addFrustum(0, 0, plinthH, deckY, coreBotR, coreTopR, 16, 0, true, true)

	// Arched iron doorway into the central stair cylinder.
	doorW := math.Min(coreBotR*1.10, 1.35)
	doorH := math.Min(H*0.13, 2.55)
	mlghtAddArchedDoorway(slots, plinthH*0.65, coreBotR*1.04, doorW, doorH, false)

	// Recessed porthole windows on the central stair cylinder.
	winOffset := rng.rangeF(0.4, 1.1)
	for i := 0; i < 3; i++ {
		frac := 0.30 + float64(i)*0.22
		wy := plinthH + shaftH*frac
		wr := coreBotR + (coreTopR-coreBotR)*frac
		mlghtAddPortholeWindow(slots, wy, wr, winOffset+float64(i)*2.05, math.Max(0.18, R*0.075), false)
	}

	// Battered outer cast-iron legs and multi-tier horizontal rings + diagonal X-bracing.
	tiers := 4
	for i := 0; i < legs; i++ {
		a := 2 * math.Pi * float64(i) / float64(legs)
		pBot := mlghtV(math.Cos(a)*botRingR, plinthH*1.15, math.Sin(a)*botRingR)
		pTop := mlghtV(math.Cos(a)*topRingR, deckY, math.Sin(a)*topRingR)
		slots.iron.addStrut(pBot, pTop, legR, 8)
	}

	for t := 0; t < tiers; t++ {
		f0 := float64(t) / float64(tiers)
		f1 := float64(t+1) / float64(tiers)
		y0 := plinthH*1.15 + f0*(deckY-plinthH*1.15)
		y1 := plinthH*1.15 + f1*(deckY-plinthH*1.15)
		r0 := botRingR + (topRingR-botRingR)*f0
		r1 := botRingR + (topRingR-botRingR)*f1

		for i := 0; i < legs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(legs)
			a1 := 2 * math.Pi * float64((i+1)%legs) / float64(legs)

			p00 := mlghtV(math.Cos(a0)*r0, y0, math.Sin(a0)*r0)
			p10 := mlghtV(math.Cos(a1)*r0, y0, math.Sin(a1)*r0)
			p01 := mlghtV(math.Cos(a0)*r1, y1, math.Sin(a0)*r1)
			p11 := mlghtV(math.Cos(a1)*r1, y1, math.Sin(a1)*r1)

			// Horizontal compression beam at tier top.
			slots.stripe.addStrut(p01, p11, braceR*1.15, 6)
			// Diagonal X-bracing tension rods across outer bay.
			slots.iron.addStrut(p00, p11, braceR*0.72, 5)
			slots.iron.addStrut(p10, p01, braceR*0.72, 5)
			// Radial tie strut from outer node to central stair cylinder.
			coreR := coreBotR + (coreTopR-coreBotR)*f1
			pCore := mlghtV(math.Cos(a0)*coreR, y1, math.Sin(a0)*coreR)
			slots.iron.addStrut(p01, pCore, braceR*0.80, 5)
		}
	}

	// Enclosed octagonal watchroom just below the gallery deck.
	watchH := shaftH * 0.16
	slots.stripe.addFrustum(0, 0, deckY-watchH, deckY, topRingR*0.86, topRingR*0.92, 8, math.Pi/8.0, true, true)

	// Cantilevered cast-iron gallery deck, glazed lantern room, cupola dome & lightning rod.
	deckR := topRingR * 1.48
	mlghtAddGalleryDeck(slots, deckY, topRingR*0.92, deckR, 16, mlghtStyleSkeletal)

	lensAngle := rng.rangeF(0, 2*math.Pi)
	mlghtAddLanternAndCupola(slots, deckY+math.Max(0.12, deckR*0.06), topRingR*0.82, lanternH, cupolaH, finialH, lensAngle, mlghtStyleSkeletal)
}

func mlghtBuildScifi(slots *mlghtMatSlots, opts mlghtOptions, rng *mlghtRNG) {
	H := opts.Height
	R := opts.BaseRadius

	plinthH := H * 0.15
	shaftH := H * 0.54
	lanternH := H * 0.14
	cupolaH := H * 0.08
	finialH := H * 0.09

	deckY := plinthH + shaftH

	// Armored hexagonal/octagonal offshore concrete-and-alloy plinth with sloped wave-breaker skirt.
	slots.plinth.addFrustum(0, 0, 0, plinthH*0.55, R*1.16, R*1.02, 8, math.Pi/8.0, true, true)
	slots.stripe.addFrustum(0, 0, plinthH*0.55, plinthH, R*0.98, R*0.88, 8, math.Pi/8.0, true, true)

	// Faceted composite tower shaft with alternating armor collar segments.
	shaftBotR := R * 0.80
	shaftTopR := R * 0.52
	segments := 4
	for s := 0; s < segments; s++ {
		t0 := float64(s) / float64(segments)
		t1 := float64(s+1) / float64(segments)
		y0 := plinthH + t0*shaftH
		y1 := plinthH + t1*shaftH
		r0 := shaftBotR + (shaftTopR-shaftBotR)*t0
		r1 := shaftBotR + (shaftTopR-shaftBotR)*t1
		slots.primary.addFrustum(0, 0, y0, y1, r0, r1, 8, math.Pi/8.0, s == 0, s == segments-1)
		if s > 0 {
			slots.stripe.addFrustum(0, 0, y0-0.12, y0+0.16, r0*1.06, r0*1.06, 8, math.Pi/8.0, true, true)
		}
	}

	// Four external tapered structural buttress fins with glowing vertical conduit strips.
	finCount := 4
	for i := 0; i < finCount; i++ {
		a := math.Pi*0.25 + 0.5*math.Pi*float64(i)
		c, s := math.Cos(a), math.Sin(a)
		// Buttress spine from plinth edge up to deck underside.
		pBot := mlghtV(c*R*1.02, plinthH*0.50, s*R*1.02)
		pMid := mlghtV(c*shaftBotR*1.08, plinthH+shaftH*0.42, s*shaftBotR*1.08)
		pTop := mlghtV(c*shaftTopR*1.12, deckY-0.15, s*shaftTopR*1.12)
		finR := math.Max(0.11, R*0.055)
		slots.stripe.addStrut(pBot, pMid, finR*1.25, 6)
		slots.stripe.addStrut(pMid, pTop, finR*0.95, 6)
		// Thin vertical energy conduit along each buttress.
		slots.beacon.addStrut(
			mlghtV(c*shaftBotR*1.16, plinthH+shaftH*0.18, s*shaftBotR*1.16),
			mlghtV(c*shaftTopR*1.18, deckY-shaftH*0.12, s*shaftTopR*1.18),
			finR*0.26, 5,
		)
	}

	// Recessed armored blast doorway on +Z.
	doorW := math.Min(R*0.54, 1.50)
	doorH := math.Min(H*0.13, 2.70)
	mlghtAddArchedDoorway(slots, plinthH*0.55, shaftBotR*1.02, doorW, doorH, true)

	// Recessed armored viewport portholes on alternating faces.
	winPhase := rng.rangeF(0.0, math.Pi*0.5)
	for i := 0; i < 4; i++ {
		frac := 0.28 + float64(i)*0.18
		wy := plinthH + shaftH*frac
		wr := shaftBotR + (shaftTopR-shaftBotR)*frac
		ang := winPhase + math.Pi*0.5*float64(i)
		mlghtAddPortholeWindow(slots, wy, wr, ang, math.Max(0.22, R*0.095), true)
	}

	// Cantilevered offshore sensor gallery deck, armored laser-beacon chamber, radome & spire.
	deckR := shaftTopR * 1.56
	mlghtAddGalleryDeck(slots, deckY, shaftTopR, deckR, 12, mlghtStyleScifi)

	lensAngle := rng.rangeF(0, 2*math.Pi)
	mlghtAddLanternAndCupola(slots, deckY+math.Max(0.14, deckR*0.06), shaftTopR*0.88, lanternH, cupolaH, finialH, lensAngle, mlghtStyleScifi)
}

// -----------------------------------------------------------------------------
// Scene assembly, grounding & GLB export
// -----------------------------------------------------------------------------

func mlghtBuildScene(opts mlghtOptions) (*scenemodel.Built, mlghtReport, error) {
	rng := mlghtNewRNG(opts.Seed)
	slots := mlghtNewMatSlots()

	switch opts.Style {
	case mlghtStyleSkeletal:
		mlghtBuildSkeletal(slots, opts, rng)
	case mlghtStyleScifi:
		mlghtBuildScifi(slots, opts, rng)
	default:
		mlghtBuildCoastal(slots, opts, rng)
	}

	// Measure raw bounds and ground cleanly at y = 0, centered horizontally in XZ.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range slots.all() {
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

	rawH := math.Max(rawMax[1]-rawMin[1], 1e-6)
	sy := opts.Height / rawH
	invSY := 1.0 / sy
	cx := (rawMin[0] + rawMax[0]) * 0.5
	cz := (rawMin[2] + rawMax[2]) * 0.5

	for _, sub := range slots.all() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32(float64(p.X) - cx),
				Y: float32((float64(p.Y) - rawMin[1]) * sy),
				Z: float32(float64(p.Z) - cz),
			}
			if math.Abs(sy-1.0) > 1e-6 {
				n := sub.normals[i]
				nn := mlghtNorm(mlghtV(float64(n.X), float64(n.Y)*invSY, float64(n.Z)))
				sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
			}
		}
	}

	palette := mlghtMaterialPalette(opts.Style, opts.Material, opts.Lit)
	subs := slots.all()
	parts := make([]scenemodel.Part, 0, len(subs))
	matNames := make([]string, 0, len(subs))
	hasEmissive := false

	for i, sub := range subs {
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		mat := palette[i]
		if mat.Emissive.X > 0 || mat.Emissive.Y > 0 || mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("lighthouse_tower")
	if err := root.AddChild(node); err != nil {
		return nil, mlghtReport{}, fmt.Errorf("gen mesh lighthouse: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lighthouse_tower": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lighthouse_tower",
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

	rep := mlghtReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Height:      mlghtRound6(bMax[1] - bMin[1]),
		BaseRadius:  mlghtRound6(opts.BaseRadius),
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mlghtCleanVec3(bMin),
		BoundsMax:   mlghtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlghtRound6(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mlghtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		v[i] = mlghtRound6(v[i])
	}
	return v
}

func mlghtWriteGLB(outPath string, opts mlghtOptions) (mlghtReport, error) {
	built, rep, err := mlghtBuildScene(opts)
	if err != nil {
		return mlghtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlghtReport{}, fmt.Errorf("gen mesh lighthouse: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlghtReport{}, fmt.Errorf("gen mesh lighthouse: mkdir: %w", err)
	}
	if err := mlghtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlghtReport{}, fmt.Errorf("gen mesh lighthouse: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mlghtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshlighthouse-*.tmp")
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
