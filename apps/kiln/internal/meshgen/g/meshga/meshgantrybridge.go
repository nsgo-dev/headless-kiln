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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshgantrybridgeCommand = &clikit.Command{
	Name:    "meshgantrybridge",
	Summary: "Generate procedural industrial overhead catwalk, highway truss sign gantry, and sci-fi hangar boarding gantry bridge GLBs (catwalk, highway, hangar)",
	Define:  mgntbDefine,
}

const (
	mgntbDefaultStyle    = "catwalk"
	mgntbDefaultMaterial = "galvanized"
	mgntbDefaultLit      = true
	mgntbDefaultSeed     = int64(1)
)

type mgntbOptions struct {
	Style    string
	Span     float64
	Width    float64
	Height   float64
	Material string
	Lit      bool
	Seed     int64
}

type mgntbReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Span        float64    `json:"span"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mgntbResult struct {
	clikit.Result
	mgntbReport
}

func mgntbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		span     float64
		width    float64
		height   float64
		material string
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgntbDefaultStyle, "gantry bridge `style`: catwalk, highway, or hangar; kiln gen mesh catwalk is the full version of catwalk")
	fs.Float64Var(&span, "span", 0, "bridge clear `span` along X in meters (0 uses style default)")
	fs.Float64Var(&width, "width", 0, "bridge deck `width` along Z in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "clearance `height` to deck underside in meters (0 uses style default)")
	fs.StringVar(&material, "material", mgntbDefaultMaterial, "steel surface `preset`: galvanized, weathered, painted, or titanium")
	fs.BoolVar(&lit, "lit", mgntbDefaultLit, "enable overhead floodlight pods, sign illuminators, and warning beacons")
	fs.Int64Var(&seed, "seed", mgntbDefaultSeed, "deterministic PRNG `seed` for sign layouts, conduit runs, and fixture details")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gantrybridge takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gantrybridge needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mgntbValidStyle(style) {
			return clikit.Usagef("-style must be catwalk, highway, or hangar, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if !mgntbValidMaterial(material) {
			return clikit.Usagef("-material must be galvanized, weathered, painted, or titanium, got %q", material)
		}

		if math.IsNaN(span) || math.IsInf(span, 0) || span < 0 {
			return clikit.Usagef("-span must be finite and >= 0, got %v", span)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := mgntbOptions{
			Style:    style,
			Span:     span,
			Width:    width,
			Height:   height,
			Material: material,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mgntbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgntbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgantrybridge"},
			mgntbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, span=%.2fm, width=%.2fm, height=%.2fm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Span, rep.Width, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgntbValidStyle(s string) bool {
	switch s {
	case "catwalk", "highway", "hangar":
		return true
	default:
		return false
	}
}

func mgntbValidMaterial(m string) bool {
	switch m {
	case "galvanized", "weathered", "painted", "titanium":
		return true
	default:
		return false
	}
}

func mgntbDefaultDims(style string) (span, width, height float64) {
	switch style {
	case "highway":
		return 16.0, 2.2, 5.8
	case "hangar":
		return 12.0, 2.4, 5.2
	default: // catwalk
		return 10.0, 1.6, 4.5
	}
}

type mgntbConfig struct {
	style    string
	material string
	span     float64
	width    float64
	height   float64
	lit      bool
	seed     int64
}

func mgntbResolveConfig(opts mgntbOptions) (mgntbConfig, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mgntbDefaultStyle
	}
	if !mgntbValidStyle(style) {
		return mgntbConfig{}, fmt.Errorf("gen mesh gantrybridge: unknown style %q", style)
	}

	mat := strings.ToLower(strings.TrimSpace(opts.Material))
	if mat == "" {
		mat = mgntbDefaultMaterial
	}
	if !mgntbValidMaterial(mat) {
		return mgntbConfig{}, fmt.Errorf("gen mesh gantrybridge: unknown material preset %q", mat)
	}

	ds, dw, dh := mgntbDefaultDims(style)
	s := opts.Span
	if s == 0 {
		s = ds
	}
	w := opts.Width
	if w == 0 {
		w = dw
	}
	h := opts.Height
	if h == 0 {
		h = dh
	}

	if math.IsNaN(s) || math.IsInf(s, 0) || s <= 0 {
		return mgntbConfig{}, fmt.Errorf("gen mesh gantrybridge: invalid span %v", s)
	}
	if math.IsNaN(w) || math.IsInf(w, 0) || w <= 0 {
		return mgntbConfig{}, fmt.Errorf("gen mesh gantrybridge: invalid width %v", w)
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h <= 0 {
		return mgntbConfig{}, fmt.Errorf("gen mesh gantrybridge: invalid height %v", h)
	}

	// Clamp practical lower bounds so truss bays, ladder cage, and towers remain well-formed.
	if s < 5.0 {
		s = 5.0
	}
	if w < 1.1 {
		w = 1.1
	}
	if h < 3.0 {
		h = 3.0
	}

	return mgntbConfig{
		style:    style,
		material: mat,
		span:     s,
		width:    w,
		height:   h,
		lit:      opts.Lit,
		seed:     opts.Seed,
	}, nil
}

// mgntbRNG is a deterministic SplitMix64 PRNG.
type mgntbRNG struct {
	state uint64
}

func mgntbNewRNG(seed int64) *mgntbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgntbRNG{state: s}
}

func (r *mgntbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgntbRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mgntbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mgntbRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

type mgntbVec3 struct {
	x, y, z float64
}

func mgntbAdd(a, b mgntbVec3) mgntbVec3              { return mgntbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mgntbSub(a, b mgntbVec3) mgntbVec3              { return mgntbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mgntbScaleVec(a mgntbVec3, s float64) mgntbVec3 { return mgntbVec3{a.x * s, a.y * s, a.z * s} }

func mgntbCross(a, b mgntbVec3) mgntbVec3 {
	return mgntbVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mgntbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mgntbUnit(a mgntbVec3) mgntbVec3 {
	nx, ny, nz := mgntbNormalize3(a.x, a.y, a.z)
	return mgntbVec3{nx, ny, nz}
}

func mgntbLen(a mgntbVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mgntbOrthoBasis(axis mgntbVec3) (mgntbVec3, mgntbVec3, mgntbVec3) {
	w := mgntbUnit(axis)
	ref := mgntbVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mgntbVec3{1, 0, 0}
	}
	u := mgntbUnit(mgntbCross(ref, w))
	v := mgntbUnit(mgntbCross(w, u))
	return u, v, w
}

// mgntbSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mgntbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgntbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mgntbNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgntbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgntbSubmesh) addQuad(a, b, c, d, n mgntbVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with extents (sx, sy, sz).
func (m *mgntbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mgntbVec3{x0, y0, z1}, mgntbVec3{x1, y0, z1}, mgntbVec3{x1, y1, z1}, mgntbVec3{x0, y1, z1}, mgntbVec3{0, 0, 1}, 0, 0, sx, sy)
	// -Z back
	m.addQuad(mgntbVec3{x1, y0, z0}, mgntbVec3{x0, y0, z0}, mgntbVec3{x0, y1, z0}, mgntbVec3{x1, y1, z0}, mgntbVec3{0, 0, -1}, 0, 0, sx, sy)
	// +X right
	m.addQuad(mgntbVec3{x1, y0, z1}, mgntbVec3{x1, y0, z0}, mgntbVec3{x1, y1, z0}, mgntbVec3{x1, y1, z1}, mgntbVec3{1, 0, 0}, 0, 0, sz, sy)
	// -X left
	m.addQuad(mgntbVec3{x0, y0, z0}, mgntbVec3{x0, y0, z1}, mgntbVec3{x0, y1, z1}, mgntbVec3{x0, y1, z0}, mgntbVec3{-1, 0, 0}, 0, 0, sz, sy)
	// +Y top
	m.addQuad(mgntbVec3{x0, y1, z1}, mgntbVec3{x1, y1, z1}, mgntbVec3{x1, y1, z0}, mgntbVec3{x0, y1, z0}, mgntbVec3{0, 1, 0}, 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(mgntbVec3{x0, y0, z0}, mgntbVec3{x1, y0, z0}, mgntbVec3{x1, y0, z1}, mgntbVec3{x0, y0, z1}, mgntbVec3{0, -1, 0}, 0, 0, sx, sz)
}

// addBeam appends an oriented rectangular structural beam from p0 to p1 with cross-section (width, height).
func (m *mgntbSubmesh) addBeam(p0, p1 mgntbVec3, width, height float64) {
	axis := mgntbSub(p1, p0)
	length := mgntbLen(axis)
	if length < 1e-6 || width <= 1e-6 || height <= 1e-6 {
		return
	}
	u, v, w := mgntbOrthoBasis(axis)
	hu := mgntbScaleVec(u, width*0.5)
	hv := mgntbScaleVec(v, height*0.5)

	c00 := mgntbSub(mgntbSub(p0, hu), hv)
	c10 := mgntbSub(mgntbAdd(p0, hu), hv)
	c11 := mgntbAdd(mgntbAdd(p0, hu), hv)
	c01 := mgntbAdd(mgntbSub(p0, hu), hv)

	d00 := mgntbSub(mgntbSub(p1, hu), hv)
	d10 := mgntbSub(mgntbAdd(p1, hu), hv)
	d11 := mgntbAdd(mgntbAdd(p1, hu), hv)
	d01 := mgntbAdd(mgntbSub(p1, hu), hv)

	negU := mgntbScaleVec(u, -1)
	negV := mgntbScaleVec(v, -1)
	negW := mgntbScaleVec(w, -1)

	m.addQuad(c00, c10, d10, d00, negV, 0, 0, width, length)
	m.addQuad(c11, c01, d01, d11, v, 0, 0, width, length)
	m.addQuad(c10, c11, d11, d10, u, 0, 0, height, length)
	m.addQuad(c01, c00, d00, d01, negU, 0, 0, height, length)
	m.addQuad(c01, c11, c10, c00, negW, 0, 0, width, height)
	m.addQuad(d00, d10, d11, d01, w, 0, 0, width, height)
}

// addCylinder appends a closed tapered cylinder/tube from p0 (r0) to p1 (r1).
func (m *mgntbSubmesh) addCylinder(p0, p1 mgntbVec3, r0, r1 float64, segs int) {
	axis := mgntbSub(p1, p0)
	length := mgntbLen(axis)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	u, v, w := mgntbOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mgntbAdd(mgntbScaleVec(u, ca), mgntbScaleVec(v, sa))
		n := mgntbUnit(mgntbAdd(rad, mgntbScaleVec(w, slope)))

		q0 := mgntbAdd(p0, mgntbScaleVec(rad, r0))
		q1 := mgntbAdd(p1, mgntbScaleVec(rad, r1))
		ring0[i] = m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, t, length)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	// Bottom cap at p0.
	if r0 > 1e-6 {
		negW := mgntbScaleVec(w, -1)
		c0 := m.addVertex(p0.x, p0.y, p0.z, negW.x, negW.y, negW.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := (float64(i) / float64(segs)) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mgntbAdd(mgntbScaleVec(u, ca), mgntbScaleVec(v, sa))
			q := mgntbAdd(p0, mgntbScaleVec(rad, r0))
			capRing[i] = m.addVertex(q.x, q.y, q.z, negW.x, negW.y, negW.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c0, capRing[i+1], capRing[i])
		}
	}

	// Top cap at p1.
	if r1 > 1e-6 {
		c1 := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := (float64(i) / float64(segs)) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mgntbAdd(mgntbScaleVec(u, ca), mgntbScaleVec(v, sa))
			q := mgntbAdd(p1, mgntbScaleVec(rad, r1))
			capRing[i] = m.addVertex(q.x, q.y, q.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c1, capRing[i], capRing[i+1])
		}
	}
}

// addTaperedPedestal appends a frustum-like rectangular pedestal (wider at y0, narrower at y1).
func (m *mgntbSubmesh) addTaperedPedestal(cx, y0, y1, cz, sx0, sz0, sx1, sz1 float64) {
	if y1 <= y0+1e-6 {
		return
	}
	hx0, hz0 := sx0*0.5, sz0*0.5
	hx1, hz1 := sx1*0.5, sz1*0.5

	b00 := mgntbVec3{cx - hx0, y0, cz + hz0}
	b10 := mgntbVec3{cx + hx0, y0, cz + hz0}
	b11 := mgntbVec3{cx + hx0, y0, cz - hz0}
	b01 := mgntbVec3{cx - hx0, y0, cz - hz0}

	t00 := mgntbVec3{cx - hx1, y1, cz + hz1}
	t10 := mgntbVec3{cx + hx1, y1, cz + hz1}
	t11 := mgntbVec3{cx + hx1, y1, cz - hz1}
	t01 := mgntbVec3{cx - hx1, y1, cz - hz1}

	h := y1 - y0
	// +Z face
	nF := mgntbUnit(mgntbCross(mgntbSub(b10, b00), mgntbSub(t00, b00)))
	m.addQuad(b00, b10, t10, t00, nF, 0, 0, sx0, h)
	// -Z face
	nB := mgntbUnit(mgntbCross(mgntbSub(b01, b11), mgntbSub(t11, b11)))
	m.addQuad(b11, b01, t01, t11, nB, 0, 0, sx0, h)
	// +X face
	nR := mgntbUnit(mgntbCross(mgntbSub(b11, b10), mgntbSub(t10, b10)))
	m.addQuad(b10, b11, t11, t10, nR, 0, 0, sz0, h)
	// -X face
	nL := mgntbUnit(mgntbCross(mgntbSub(b00, b01), mgntbSub(t01, b01)))
	m.addQuad(b01, b00, t00, t01, nL, 0, 0, sz0, h)
	// Top and bottom
	m.addQuad(t00, t10, t11, t01, mgntbVec3{0, 1, 0}, 0, 0, sx1, sz1)
	m.addQuad(b01, b11, b10, b00, mgntbVec3{0, -1, 0}, 0, 0, sx0, sz0)
}

type mgntbMeshSet struct {
	steelPrimary *mgntbSubmesh
	steelDark    *mgntbSubmesh
	grating      *mgntbSubmesh
	safetyTrim   *mgntbSubmesh
	concrete     *mgntbSubmesh
	signBoard    *mgntbSubmesh
	signGraphic  *mgntbSubmesh
	chrome       *mgntbSubmesh
	cableRubber  *mgntbSubmesh
	lightHousing *mgntbSubmesh
	darkLens     *mgntbSubmesh
	glowLight    *mgntbSubmesh
	glowBeacon   *mgntbSubmesh
}

func mgntbNewMeshSet() *mgntbMeshSet {
	return &mgntbMeshSet{
		steelPrimary: &mgntbSubmesh{},
		steelDark:    &mgntbSubmesh{},
		grating:      &mgntbSubmesh{},
		safetyTrim:   &mgntbSubmesh{},
		concrete:     &mgntbSubmesh{},
		signBoard:    &mgntbSubmesh{},
		signGraphic:  &mgntbSubmesh{},
		chrome:       &mgntbSubmesh{},
		cableRubber:  &mgntbSubmesh{},
		lightHousing: &mgntbSubmesh{},
		darkLens:     &mgntbSubmesh{},
		glowLight:    &mgntbSubmesh{},
		glowBeacon:   &mgntbSubmesh{},
	}
}

func (ms *mgntbMeshSet) all() []*mgntbSubmesh {
	return []*mgntbSubmesh{
		ms.steelPrimary, ms.steelDark, ms.grating, ms.safetyTrim,
		ms.concrete, ms.signBoard, ms.signGraphic, ms.chrome,
		ms.cableRubber, ms.lightHousing, ms.darkLens, ms.glowLight, ms.glowBeacon,
	}
}

func mgntbGroundAll(ms *mgntbMeshSet) {
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(-minY)
	for _, sub := range ms.all() {
		for i := range sub.positions {
			sub.positions[i].Y += shift
		}
	}
}

type mgntbPalette struct {
	steelPrimary  math3d.Vec4
	steelRough    float32
	steelMetal    float32
	steelDark     math3d.Vec4
	grating       math3d.Vec4
	safetyTrim    math3d.Vec4
	signBoard     math3d.Vec4
	glowLightBase math3d.Vec4
	glowLightEmis math3d.Vec3
	beaconBase    math3d.Vec4
	beaconEmis    math3d.Vec3
}

func mgntbResolvePalette(style, material string) mgntbPalette {
	var p mgntbPalette

	// Base structural steel driven by -material preset.
	switch material {
	case "weathered":
		p.steelPrimary = math3d.Vec4{X: 0.36, Y: 0.27, Z: 0.22, W: 1.0}
		p.steelRough = 0.72
		p.steelMetal = 0.58
		p.steelDark = math3d.Vec4{X: 0.20, Y: 0.16, Z: 0.14, W: 1.0}
		p.grating = math3d.Vec4{X: 0.28, Y: 0.24, Z: 0.21, W: 1.0}
	case "painted":
		p.steelPrimary = math3d.Vec4{X: 0.24, Y: 0.34, Z: 0.42, W: 1.0}
		p.steelRough = 0.44
		p.steelMetal = 0.32
		p.steelDark = math3d.Vec4{X: 0.16, Y: 0.20, Z: 0.24, W: 1.0}
		p.grating = math3d.Vec4{X: 0.32, Y: 0.36, Z: 0.39, W: 1.0}
	case "titanium":
		p.steelPrimary = math3d.Vec4{X: 0.68, Y: 0.72, Z: 0.76, W: 1.0}
		p.steelRough = 0.28
		p.steelMetal = 0.88
		p.steelDark = math3d.Vec4{X: 0.22, Y: 0.26, Z: 0.31, W: 1.0}
		p.grating = math3d.Vec4{X: 0.42, Y: 0.46, Z: 0.50, W: 1.0}
	default: // galvanized
		p.steelPrimary = math3d.Vec4{X: 0.62, Y: 0.65, Z: 0.67, W: 1.0}
		p.steelRough = 0.38
		p.steelMetal = 0.82
		p.steelDark = math3d.Vec4{X: 0.25, Y: 0.27, Z: 0.29, W: 1.0}
		p.grating = math3d.Vec4{X: 0.46, Y: 0.49, Z: 0.52, W: 1.0}
	}

	// Style-specific safety accents, signage, and emissive color temperature.
	switch style {
	case "highway":
		p.safetyTrim = math3d.Vec4{X: 0.92, Y: 0.66, Z: 0.08, W: 1.0} // highway amber-yellow
		p.signBoard = math3d.Vec4{X: 0.05, Y: 0.36, Z: 0.20, W: 1.0}  // highway reflective green
		p.glowLightBase = math3d.Vec4{X: 0.96, Y: 0.98, Z: 1.0, W: 1.0}
		p.glowLightEmis = math3d.Vec3{X: 2.4, Y: 2.5, Z: 2.7}
		p.beaconBase = math3d.Vec4{X: 1.0, Y: 0.52, Z: 0.08, W: 1.0}
		p.beaconEmis = math3d.Vec3{X: 2.8, Y: 1.25, Z: 0.15}
	case "hangar":
		p.safetyTrim = math3d.Vec4{X: 0.94, Y: 0.46, Z: 0.10, W: 1.0} // aerospace hazard orange
		p.signBoard = math3d.Vec4{X: 0.12, Y: 0.18, Z: 0.26, W: 1.0}  // dark navy hangar bay plate
		p.glowLightBase = math3d.Vec4{X: 0.68, Y: 0.92, Z: 1.0, W: 1.0}
		p.glowLightEmis = math3d.Vec3{X: 1.15, Y: 2.35, Z: 3.0}
		p.beaconBase = math3d.Vec4{X: 0.18, Y: 0.95, Z: 0.85, W: 1.0}
		p.beaconEmis = math3d.Vec3{X: 0.35, Y: 2.5, Z: 2.2}
	default: // catwalk
		p.safetyTrim = math3d.Vec4{X: 0.95, Y: 0.76, Z: 0.08, W: 1.0} // OSHA safety yellow
		p.signBoard = math3d.Vec4{X: 0.15, Y: 0.22, Z: 0.28, W: 1.0}  // industrial slate placard
		p.glowLightBase = math3d.Vec4{X: 1.0, Y: 0.93, Z: 0.76, W: 1.0}
		p.glowLightEmis = math3d.Vec3{X: 2.6, Y: 2.1, Z: 1.25}
		p.beaconBase = math3d.Vec4{X: 1.0, Y: 0.22, Z: 0.14, W: 1.0}
		p.beaconEmis = math3d.Vec3{X: 2.8, Y: 0.45, Z: 0.22}
	}

	return p
}

// mgntbBuild constructs the complete procedural gantry bridge scene.
func mgntbBuild(opts mgntbOptions) (*scenemodel.Built, mgntbReport, error) {
	cfg, err := mgntbResolveConfig(opts)
	if err != nil {
		return nil, mgntbReport{}, err
	}

	rng := mgntbNewRNG(cfg.seed)
	ms := mgntbNewMeshSet()

	// Core layout parameters shared across towers, deck, handrails, ladder, and fixtures.
	deckUndersideY := cfg.height
	deckThick := 0.18
	if cfg.style == "highway" {
		deckThick = 0.22
	} else if cfg.style == "hangar" {
		deckThick = 0.24
	}
	deckTopY := deckUndersideY + deckThick

	trussDepth := 1.15
	if cfg.style == "highway" {
		trussDepth = math.Max(1.65, cfg.span*0.105)
	} else if cfg.style == "hangar" {
		trussDepth = 1.45
	}

	towerLenX := 1.05
	if cfg.style == "highway" {
		towerLenX = 1.40
	} else if cfg.style == "hangar" {
		towerLenX = 1.35
	}
	towerDepthZ := cfg.width + 0.30

	leftTowerX := -cfg.span * 0.5
	rightTowerX := cfg.span * 0.5

	// 1. Twin vertical steel lattice support towers with bolted baseplates and footings.
	for _, side := range []float64{-1.0, 1.0} {
		tx := side * cfg.span * 0.5
		mgntbBuildTower(ms, cfg, tx, towerLenX, towerDepthZ, deckUndersideY, trussDepth)
	}

	// 2. Overhead truss cross-girder deck and steel grating walkway.
	mgntbBuildOverheadDeck(ms, cfg, leftTowerX, rightTowerX, towerLenX, deckUndersideY, deckTopY, trussDepth)

	// 3. Safety handrails, mid-rails, kickplates, and ladder landing gate.
	mgntbBuildHandrails(ms, cfg, leftTowerX, rightTowerX, towerLenX, deckTopY)

	// 4. Vertical caged access ladder mounted on the outer -X face of the left tower.
	mgntbBuildCagedLadder(ms, cfg, leftTowerX, towerLenX, deckTopY)

	// 5. Style-specific overhead signboards, toll sensors, retractable boarding bay, and floodlight pods.
	switch cfg.style {
	case "highway":
		mgntbBuildHighwayFixtures(ms, cfg, rng, leftTowerX, rightTowerX, deckUndersideY, deckTopY, trussDepth)
	case "hangar":
		mgntbBuildHangarFixtures(ms, cfg, rng, leftTowerX, rightTowerX, towerLenX, deckUndersideY, deckTopY, trussDepth)
	default:
		mgntbBuildCatwalkFixtures(ms, cfg, rng, leftTowerX, rightTowerX, deckUndersideY, deckTopY, trussDepth)
	}

	// Ground cleanly on y = 0.
	mgntbGroundAll(ms)

	pal := mgntbResolvePalette(cfg.style, cfg.material)

	type mgntbMatDef struct {
		sub      *mgntbSubmesh
		mat      scenemodel.Material
		emissive bool
	}

	matDefs := []mgntbMatDef{
		{
			sub: ms.steelPrimary,
			mat: scenemodel.Material{
				Name:      "gantry_steel_primary",
				BaseColor: pal.steelPrimary,
				Roughness: pal.steelRough,
				Metallic:  pal.steelMetal,
			},
		},
		{
			sub: ms.steelDark,
			mat: scenemodel.Material{
				Name:      "gantry_steel_dark",
				BaseColor: pal.steelDark,
				Roughness: 0.52,
				Metallic:  0.76,
			},
		},
		{
			sub: ms.grating,
			mat: scenemodel.Material{
				Name:      "gantry_grating_deck",
				BaseColor: pal.grating,
				Roughness: 0.48,
				Metallic:  0.78,
			},
		},
		{
			sub: ms.safetyTrim,
			mat: scenemodel.Material{
				Name:      "gantry_safety_trim",
				BaseColor: pal.safetyTrim,
				Roughness: 0.36,
				Metallic:  0.14,
			},
		},
		{
			sub: ms.concrete,
			mat: scenemodel.Material{
				Name:      "gantry_concrete_footing",
				BaseColor: math3d.Vec4{X: 0.54, Y: 0.54, Z: 0.52, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.signBoard,
			mat: scenemodel.Material{
				Name:      "gantry_signboard",
				BaseColor: pal.signBoard,
				Roughness: 0.32,
				Metallic:  0.12,
			},
		},
		{
			sub: ms.signGraphic,
			mat: scenemodel.Material{
				Name:      "gantry_sign_graphic",
				BaseColor: math3d.Vec4{X: 0.94, Y: 0.95, Z: 0.93, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.06,
			},
		},
		{
			sub: ms.chrome,
			mat: scenemodel.Material{
				Name:      "gantry_hardware_chrome",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1.0},
				Roughness: 0.20,
				Metallic:  0.94,
			},
		},
		{
			sub: ms.cableRubber,
			mat: scenemodel.Material{
				Name:      "gantry_cable_rubber",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0},
				Roughness: 0.82,
				Metallic:  0.04,
			},
		},
		{
			sub: ms.lightHousing,
			mat: scenemodel.Material{
				Name:      "gantry_light_housing",
				BaseColor: math3d.Vec4{X: 0.28, Y: 0.30, Z: 0.33, W: 1.0},
				Roughness: 0.40,
				Metallic:  0.72,
			},
		},
		{
			sub: ms.darkLens,
			mat: scenemodel.Material{
				Name:      "gantry_unlit_lens",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.21, Z: 0.24, W: 1.0},
				Roughness: 0.14,
				Metallic:  0.12,
			},
		},
		{
			sub:      ms.glowLight,
			emissive: true,
			mat: scenemodel.Material{
				Name:      "gantry_floodlight_glow",
				BaseColor: pal.glowLightBase,
				Roughness: 0.14,
				Metallic:  0.04,
				Emissive:  pal.glowLightEmis,
			},
		},
		{
			sub:      ms.glowBeacon,
			emissive: true,
			mat: scenemodel.Material{
				Name:      "gantry_beacon_glow",
				BaseColor: pal.beaconBase,
				Roughness: 0.16,
				Metallic:  0.04,
				Emissive:  pal.beaconEmis,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		if def.emissive {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("gantrybridge")
	if err := root.AddChild(node); err != nil {
		return nil, mgntbReport{}, fmt.Errorf("gen mesh gantrybridge: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gantrybridge": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gantrybridge",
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

	rep := mgntbReport{
		Style:       cfg.style,
		Material:    cfg.material,
		Span:        cfg.span,
		Width:       cfg.width,
		Height:      cfg.height,
		Lit:         cfg.lit,
		HasEmissive: hasEmissive,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mgntbCleanVec3(bMin),
		BoundsMax:   mgntbCleanVec3(bMax),
	}
	return built, rep, nil
}

// mgntbBuildTower constructs one vertical steel lattice support tower with concrete footing,
// bolted baseplates, corner columns, horizontal girts, X-bracing, and top warning beacons.
func mgntbBuildTower(ms *mgntbMeshSet, cfg mgntbConfig, tx, towerLenX, towerDepthZ, deckUndersideY, trussDepth float64) {
	pedestalH := 0.24
	if cfg.style == "highway" {
		pedestalH = 0.72
	} else if cfg.style == "hangar" {
		pedestalH = 0.36
	}

	// Concrete anchor plinth / crash barrier pedestal.
	ms.concrete.addTaperedPedestal(
		tx, 0, pedestalH, 0,
		towerLenX+0.52, towerDepthZ+0.64,
		towerLenX+0.34, towerDepthZ+0.42,
	)

	// Highway crash guard rail stripes on pedestal ends.
	if cfg.style == "highway" {
		for _, sz := range []float64{-1.0, 1.0} {
			ms.safetyTrim.addBox(tx, pedestalH*0.55, sz*(towerDepthZ*0.5+0.27), towerLenX+0.26, 0.14, 0.06)
		}
	}

	basePlateThick := 0.055
	basePlateY := pedestalH + basePlateThick*0.5
	legBaseY := pedestalH + basePlateThick

	topY := deckUndersideY + trussDepth
	if cfg.style == "catwalk" {
		topY = deckUndersideY + 0.18
	}

	hx := towerLenX * 0.5
	hz := towerDepthZ * 0.5
	colSize := 0.14
	if cfg.style == "highway" {
		colSize = 0.19
	} else if cfg.style == "hangar" {
		colSize = 0.18
	}

	// Corner column positions at bottom and top (slight inward batter on highway/hangar).
	batterX := 0.0
	if cfg.style == "hangar" {
		batterX = 0.10
	} else if cfg.style == "highway" {
		batterX = 0.06
	}

	type mgntbCorner struct{ sx, sz float64 }
	corners := []mgntbCorner{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}

	botPts := make([]mgntbVec3, 4)
	topPts := make([]mgntbVec3, 4)
	for i, c := range corners {
		bx := tx + c.sx*(hx+batterX)
		bz := c.sz * hz
		ex := tx + c.sx*hx
		ez := c.sz * hz
		botPts[i] = mgntbVec3{bx, legBaseY, bz}
		topPts[i] = mgntbVec3{ex, topY, ez}

		// Heavy bolted baseplate under each column leg.
		plateW := colSize + 0.24
		ms.steelDark.addBox(bx, basePlateY, bz, plateW, basePlateThick, plateW)

		// 4 corner hex anchor bolts with washers per baseplate.
		boltOff := plateW * 0.36
		for _, bsx := range []float64{-1, 1} {
			for _, bsz := range []float64{-1, 1} {
				ax := bx + bsx*boltOff
				az := bz + bsz*boltOff
				ms.chrome.addCylinder(
					mgntbVec3{ax, pedestalH + basePlateThick, az},
					mgntbVec3{ax, pedestalH + basePlateThick + 0.055, az},
					0.022, 0.020, 6,
				)
			}
		}

		// Welded triangular/rectangular gusset stiffener ribs around column base.
		ms.steelDark.addBox(bx, legBaseY+0.11, bz, colSize+0.14, 0.22, 0.032)
		ms.steelDark.addBox(bx, legBaseY+0.11, bz, 0.032, 0.22, colSize+0.14)

		// Main vertical/battered corner column.
		ms.steelPrimary.addBeam(botPts[i], topPts[i], colSize, colSize)

		// Column top bearing cap plate.
		ms.steelDark.addBox(ex, topY+0.03, ez, colSize+0.12, 0.06, colSize+0.12)
	}

	// Horizontal tie beam frame across the bottom of the tower above baseplates.
	ms.steelDark.addBox(tx, legBaseY+0.04, 0, towerLenX+batterX*2+0.18, 0.08, towerDepthZ+0.18)

	// Subdivide tower height into lattice bays with horizontal girts and X-bracing.
	towerH := deckUndersideY - legBaseY
	bays := int(math.Round(towerH / 1.35))
	if bays < 2 {
		bays = 2
	}

	lerpCorner := func(idx int, t float64) mgntbVec3 {
		a, b := botPts[idx], topPts[idx]
		return mgntbVec3{
			x: a.x + (b.x-a.x)*t,
			y: a.y + (b.y-a.y)*t,
			z: a.z + (b.z-a.z)*t,
		}
	}

	girtW := colSize * 0.56
	braceW := colSize * 0.42

	maxT := (deckUndersideY - legBaseY) / (topY - legBaseY)
	for b := 0; b <= bays; b++ {
		t := maxT * float64(b) / float64(bays)
		// Horizontal perimeter girts at each level.
		for i := 0; i < 4; i++ {
			j := (i + 1) % 4
			ms.steelPrimary.addBeam(lerpCorner(i, t), lerpCorner(j, t), girtW, girtW)
		}
		if b == bays {
			break
		}
		tNext := maxT * float64(b+1) / float64(bays)
		// X-bracing on all 4 vertical faces of the lattice tower.
		for i := 0; i < 4; i++ {
			j := (i + 1) % 4
			p00 := lerpCorner(i, t)
			p10 := lerpCorner(j, t)
			p01 := lerpCorner(i, tNext)
			p11 := lerpCorner(j, tNext)
			ms.steelDark.addBeam(p00, p11, braceW, braceW)
			ms.steelDark.addBeam(p10, p01, braceW, braceW)
		}
	}

	// Heavy saddle cross-beams under the bridge deck bearing seat.
	ms.steelPrimary.addBox(tx, deckUndersideY-0.09, 0, towerLenX+0.26, 0.18, towerDepthZ+0.26)
	// Diagonal knee braces from tower inner face up to deck girder.
	inward := -1.0
	if tx < 0 {
		inward = 1.0
	}
	kneeDrop := math.Min(1.35, towerH*0.32)
	for _, sz := range []float64{-1.0, 1.0} {
		pTower := mgntbVec3{tx + inward*hx, deckUndersideY - kneeDrop, sz * (cfg.width * 0.5)}
		pDeck := mgntbVec3{tx + inward*(hx+kneeDrop*0.85), deckUndersideY, sz * (cfg.width * 0.5)}
		ms.steelDark.addBeam(pTower, pDeck, colSize*0.72, colSize*0.72)
	}

	// Sci-fi hangar tower armor fins & vertical status strips.
	if cfg.style == "hangar" {
		outward := 1.0
		if tx < 0 {
			outward = -1.0
		}
		for _, sz := range []float64{-1.0, 1.0} {
			// Tapered outer structural rib fin.
			ms.steelPrimary.addBeam(
				mgntbVec3{tx + outward*(hx+0.34), legBaseY + 0.1, sz * (hz - 0.08)},
				mgntbVec3{tx + outward*(hx+0.08), deckUndersideY, sz * (hz - 0.08)},
				0.14, 0.22,
			)
			// Vertical illuminated accent strip along pylon front/back.
			stripTarget := ms.darkLens
			if cfg.lit {
				stripTarget = ms.glowLight
			}
			stripTarget.addBox(
				tx+outward*(hx+0.02),
				legBaseY+towerH*0.52,
				sz*(hz+0.09),
				0.06, towerH*0.62, 0.03,
			)
		}
	}

	// Tower-top aviation / safety warning beacons on outer corners.
	beaconBaseY := topY + 0.06
	if cfg.style == "catwalk" {
		beaconBaseY = deckUndersideY + trussDepth + 0.22
	}
	outX := tx + hx
	if tx < 0 {
		outX = tx - hx
	}
	for _, sz := range []float64{-1.0, 1.0} {
		bz := sz * hz
		if cfg.style == "catwalk" {
			// Short beacon mast rising from deck level corner.
			ms.steelDark.addCylinder(
				mgntbVec3{outX, topY, bz},
				mgntbVec3{outX, beaconBaseY, bz},
				0.032, 0.028, 8,
			)
		} else {
			ms.steelDark.addCylinder(
				mgntbVec3{outX, topY + 0.04, bz},
				mgntbVec3{outX, beaconBaseY + 0.24, bz},
				0.036, 0.030, 8,
			)
			beaconBaseYLocal := beaconBaseY + 0.24
			mgntbAddBeaconDome(ms, cfg.lit, outX, beaconBaseYLocal, bz)
			continue
		}
		mgntbAddBeaconDome(ms, cfg.lit, outX, beaconBaseY, bz)
	}
}

func mgntbAddBeaconDome(ms *mgntbMeshSet, lit bool, x, y, z float64) {
	ms.lightHousing.addCylinder(
		mgntbVec3{x, y, z},
		mgntbVec3{x, y + 0.07, z},
		0.075, 0.068, 10,
	)
	target := ms.darkLens
	if lit {
		target = ms.glowBeacon
	}
	target.addCylinder(
		mgntbVec3{x, y + 0.07, z},
		mgntbVec3{x, y + 0.20, z},
		0.060, 0.042, 10,
	)
	ms.lightHousing.addCylinder(
		mgntbVec3{x, y + 0.20, z},
		mgntbVec3{x, y + 0.23, z},
		0.046, 0.024, 10,
	)
}

// mgntbBuildOverheadDeck builds the full-span steel truss cross-girder and grating walkway deck.
func mgntbBuildOverheadDeck(ms *mgntbMeshSet, cfg mgntbConfig, leftX, rightX, towerLenX, deckUndersideY, deckTopY, trussDepth float64) {
	totalStartX := leftX - towerLenX*0.5
	totalEndX := rightX + towerLenX*0.5
	totalLen := totalEndX - totalStartX
	midX := (totalStartX + totalEndX) * 0.5

	halfW := cfg.width * 0.5
	chordSize := 0.14
	if cfg.style == "highway" {
		chordSize = 0.18
	} else if cfg.style == "hangar" {
		chordSize = 0.16
	}

	lowerChordY := deckUndersideY + chordSize*0.5
	upperChordY := deckUndersideY + trussDepth

	// Longitudinal lower & upper truss chords along +Z and -Z.
	for _, sz := range []float64{-1.0, 1.0} {
		cz := sz * halfW
		ms.steelPrimary.addBox(midX, lowerChordY, cz, totalLen, chordSize, chordSize)
		if cfg.style != "catwalk" {
			ms.steelPrimary.addBox(midX, upperChordY, cz, totalLen, chordSize, chordSize)
		} else {
			// Catwalk side girder has a mid-height truss top chord integrated with handrail base.
			ms.steelPrimary.addBox(midX, deckUndersideY+0.68, cz, totalLen, chordSize*0.72, chordSize*0.72)
		}
	}

	// Determine truss bay count across the span.
	bayTarget := 1.45
	if cfg.style == "highway" {
		bayTarget = 1.75
	}
	numBays := int(math.Round(totalLen / bayTarget))
	if numBays < 4 {
		numBays = 4
	}
	bayLen := totalLen / float64(numBays)

	webTopY := upperChordY
	if cfg.style == "catwalk" {
		webTopY = deckUndersideY + 0.68
	}
	webThick := chordSize * 0.55

	for i := 0; i <= numBays; i++ {
		bx := totalStartX + float64(i)*bayLen

		// Transverse floor cross-beam beneath the grating deck.
		ms.steelPrimary.addBox(bx, lowerChordY, 0, chordSize*0.75, chordSize*0.92, cfg.width+0.10)

		// Vertical truss posts on both sides.
		for _, sz := range []float64{-1.0, 1.0} {
			cz := sz * halfW
			ms.steelPrimary.addBeam(
				mgntbVec3{bx, lowerChordY, cz},
				mgntbVec3{bx, webTopY, cz},
				webThick, webThick,
			)
		}

		// Top overhead cross-beam for enclosed box truss (highway & hangar).
		if cfg.style != "catwalk" {
			ms.steelPrimary.addBox(bx, upperChordY, 0, chordSize*0.72, chordSize*0.80, cfg.width+0.08)
		}

		if i == numBays {
			break
		}
		bxNext := totalStartX + float64(i+1)*bayLen

		// Alternating Warren truss diagonal web members on front (+Z) and back (-Z).
		for _, sz := range []float64{-1.0, 1.0} {
			cz := sz * halfW
			if i%2 == 0 {
				ms.steelDark.addBeam(
					mgntbVec3{bx, lowerChordY, cz},
					mgntbVec3{bxNext, webTopY, cz},
					webThick*0.85, webThick*0.85,
				)
			} else {
				ms.steelDark.addBeam(
					mgntbVec3{bx, webTopY, cz},
					mgntbVec3{bxNext, lowerChordY, cz},
					webThick*0.85, webThick*0.85,
				)
			}
		}

		// Horizontal under-deck wind bracing diagonal.
		ms.steelDark.addBeam(
			mgntbVec3{bx, lowerChordY - 0.02, -halfW + 0.08},
			mgntbVec3{bxNext, lowerChordY - 0.02, halfW - 0.08},
			webThick*0.65, webThick*0.55,
		)

		// Top horizontal wind bracing for highway & hangar box trusses.
		if cfg.style != "catwalk" {
			ms.steelDark.addBeam(
				mgntbVec3{bx, upperChordY, halfW - 0.08},
				mgntbVec3{bxNext, upperChordY, -halfW + 0.08},
				webThick*0.65, webThick*0.55,
			)
		}
	}

	// Steel grating walkway deck: longitudinal stringers + transverse grating slats.
	deckY := deckTopY - 0.028
	deckW := cfg.width - 0.14
	numStringers := 4
	if cfg.width > 2.0 {
		numStringers = 5
	}
	for s := 0; s < numStringers; s++ {
		frac := float64(s)/float64(numStringers-1) - 0.5
		sz := frac * (deckW - 0.12)
		ms.steelDark.addBox(midX, deckY-0.02, sz, totalLen-0.04, 0.045, 0.05)
	}

	// Individual slatted steel grating bars across the span for tactile industrial texture.
	slatPitch := 0.16
	numSlats := int(math.Floor((totalLen - 0.12) / slatPitch))
	if numSlats < 8 {
		numSlats = 8
	}
	actualPitch := (totalLen - 0.12) / float64(numSlats)
	for i := 0; i <= numSlats; i++ {
		sx := totalStartX + 0.06 + float64(i)*actualPitch
		ms.grating.addBox(sx, deckY, 0, actualPitch*0.62, 0.036, deckW)
	}

	// Anti-slip edge nosing strips along both walkway borders.
	for _, sz := range []float64{-1.0, 1.0} {
		ms.safetyTrim.addBox(midX, deckTopY+0.008, sz*(deckW*0.5-0.03), totalLen-0.08, 0.016, 0.06)
	}
}

// mgntbBuildHandrails builds safety handrails, mid-rails, stanchion posts, and toe-board kickplates.
func mgntbBuildHandrails(ms *mgntbMeshSet, cfg mgntbConfig, leftX, rightX, towerLenX, deckTopY float64) {
	totalStartX := leftX - towerLenX*0.5
	totalEndX := rightX + towerLenX*0.5
	totalLen := totalEndX - totalStartX
	midX := (totalStartX + totalEndX) * 0.5

	railZ := cfg.width*0.5 - 0.05
	railH := 1.10
	midRailH := 0.58
	kickH := 0.15
	railRad := 0.024

	// Longitudinal rails & kickplates on both +Z and -Z sides.
	for _, sz := range []float64{-1.0, 1.0} {
		z := sz * railZ
		// Solid toe-board kickplate.
		ms.safetyTrim.addBox(midX, deckTopY+kickH*0.5, z, totalLen-0.04, kickH, 0.024)

		// Top handrail and mid-rail tubes.
		ms.safetyTrim.addCylinder(
			mgntbVec3{totalStartX, deckTopY + railH, z},
			mgntbVec3{totalEndX, deckTopY + railH, z},
			railRad, railRad, 8,
		)
		ms.safetyTrim.addCylinder(
			mgntbVec3{totalStartX, deckTopY + midRailH, z},
			mgntbVec3{totalEndX, deckTopY + midRailH, z},
			railRad*0.82, railRad*0.82, 8,
		)

		// Vertical stanchions every ~1.4m.
		numPosts := int(math.Round(totalLen / 1.40))
		if numPosts < 4 {
			numPosts = 4
		}
		for i := 0; i <= numPosts; i++ {
			px := totalStartX + totalLen*float64(i)/float64(numPosts)
			topZ := z
			if cfg.style == "hangar" {
				// Subtle outward cant on sci-fi hangar safety stanchions.
				topZ = z + sz*0.04
			}
			ms.safetyTrim.addCylinder(
				mgntbVec3{px, deckTopY, z},
				mgntbVec3{px, deckTopY + railH, topZ},
				railRad*0.95, railRad*0.95, 8,
			)
			// Base mounting flange on deck.
			ms.steelDark.addBox(px, deckTopY+0.015, z, 0.08, 0.03, 0.08)
		}
	}

	// End closure rail on +X right end.
	ms.safetyTrim.addBox(totalEndX, deckTopY+kickH*0.5, 0, 0.024, kickH, railZ*2)
	ms.safetyTrim.addCylinder(
		mgntbVec3{totalEndX, deckTopY + railH, -railZ},
		mgntbVec3{totalEndX, deckTopY + railH, railZ},
		railRad, railRad, 8,
	)
	ms.safetyTrim.addCylinder(
		mgntbVec3{totalEndX, deckTopY + midRailH, -railZ},
		mgntbVec3{totalEndX, deckTopY + midRailH, railZ},
		railRad*0.82, railRad*0.82, 8,
	)

	// Left end (-X) has a central 0.66m opening for the caged access ladder + spring safety gate.
	gateHalf := 0.33
	for _, sz := range []float64{-1.0, 1.0} {
		zInner := sz * gateHalf
		zOuter := sz * railZ
		if math.Abs(zOuter-zInner) > 0.08 {
			ms.safetyTrim.addBox(totalStartX, deckTopY+kickH*0.5, (zInner+zOuter)*0.5, 0.024, kickH, math.Abs(zOuter-zInner))
			ms.safetyTrim.addCylinder(
				mgntbVec3{totalStartX, deckTopY + railH, zInner},
				mgntbVec3{totalStartX, deckTopY + railH, zOuter},
				railRad, railRad, 8,
			)
			ms.safetyTrim.addCylinder(
				mgntbVec3{totalStartX, deckTopY + midRailH, zInner},
				mgntbVec3{totalStartX, deckTopY + midRailH, zOuter},
				railRad*0.82, railRad*0.82, 8,
			)
		}
		// Gate frame upright posts.
		ms.safetyTrim.addCylinder(
			mgntbVec3{totalStartX, deckTopY, zInner},
			mgntbVec3{totalStartX, deckTopY + railH, zInner},
			railRad*0.95, railRad*0.95, 8,
		)
	}
	// Self-closing safety gate bar slightly swung inward (+X).
	ms.safetyTrim.addCylinder(
		mgntbVec3{totalStartX + 0.08, deckTopY + railH - 0.12, -gateHalf + 0.02},
		mgntbVec3{totalStartX + 0.08, deckTopY + railH - 0.12, gateHalf - 0.02},
		railRad*0.75, railRad*0.75, 8,
	)
}

// mgntbBuildCagedLadder builds a vertical industrial access ladder with full OSHA safety cage
// on the outer -X face of the left support tower.
func mgntbBuildCagedLadder(ms *mgntbMeshSet, cfg mgntbConfig, leftTowerX, towerLenX, deckTopY float64) {
	ladderX := leftTowerX - towerLenX*0.5 - 0.24
	ladderHalfW := 0.24
	railTopY := deckTopY + 1.10
	railBotY := 0.22

	// Twin vertical ladder side rails.
	for _, sz := range []float64{-1.0, 1.0} {
		rz := sz * ladderHalfW
		ms.steelDark.addBox(ladderX, (railBotY+railTopY)*0.5, rz, 0.055, railTopY-railBotY, 0.028)
		// Gooseneck top walk-through curve onto the bridge deck.
		ms.steelDark.addBeam(
			mgntbVec3{ladderX, railTopY, rz},
			mgntbVec3{leftTowerX - towerLenX*0.5, railTopY, rz},
			0.036, 0.036,
		)
	}

	// Non-slip circular chrome/galvanized rungs every 0.30m.
	rungPitch := 0.30
	for y := railBotY + 0.18; y <= deckTopY+0.04; y += rungPitch {
		ms.chrome.addCylinder(
			mgntbVec3{ladderX, y, -ladderHalfW},
			mgntbVec3{ladderX, y, ladderHalfW},
			0.015, 0.015, 8,
		)
	}

	// Stand-off wall mounting brackets tying the ladder to the left tower face.
	towerOuterX := leftTowerX - towerLenX*0.5
	for y := 1.0; y < deckTopY; y += 1.45 {
		for _, sz := range []float64{-1.0, 1.0} {
			rz := sz * ladderHalfW
			ms.steelDark.addBox((ladderX+towerOuterX)*0.5, y, rz, math.Abs(towerOuterX-ladderX)+0.04, 0.05, 0.04)
		}
	}

	// Safety cage hoops starting at y = 2.15m up to deckTopY + 1.08m.
	cageStartY := 2.15
	if cageStartY > deckTopY-0.8 {
		cageStartY = math.Max(1.2, deckTopY-1.2)
	}
	cageEndY := deckTopY + 1.08
	cageRadius := 0.38
	cageCenterX := ladderX - 0.34
	hoopSegs := 10

	hoopYs := make([]float64, 0, 8)
	for y := cageStartY; y <= cageEndY+0.01; y += 0.92 {
		hoopYs = append(hoopYs, y)
	}
	if len(hoopYs) == 0 || cageEndY-hoopYs[len(hoopYs)-1] > 0.35 {
		hoopYs = append(hoopYs, cageEndY)
	}

	// Draw semicircular/horseshoe steel cage hoops around the -X climber space.
	for hi, hy := range hoopYs {
		r := cageRadius
		if hi == 0 {
			// Flared bottom entry hoop for safe climber entry.
			r = cageRadius + 0.07
		}
		for s := 0; s < hoopSegs; s++ {
			a0 := -math.Pi*0.62 + (math.Pi*1.24)*float64(s)/float64(hoopSegs)
			a1 := -math.Pi*0.62 + (math.Pi*1.24)*float64(s+1)/float64(hoopSegs)
			p0 := mgntbVec3{cageCenterX - math.Cos(a0)*r, hy, math.Sin(a0) * r}
			p1 := mgntbVec3{cageCenterX - math.Cos(a1)*r, hy, math.Sin(a1) * r}
			ms.safetyTrim.addBeam(p0, p1, 0.022, 0.042)
		}
		// Connect hoop ends back to ladder rails.
		for _, sz := range []float64{-1.0, 1.0} {
			aEnd := sz * math.Pi * 0.62
			pHoop := mgntbVec3{cageCenterX - math.Cos(aEnd)*r, hy, math.Sin(aEnd) * r}
			pRail := mgntbVec3{ladderX, hy, sz * ladderHalfW}
			ms.safetyTrim.addBeam(pHoop, pRail, 0.022, 0.042)
		}
	}

	// 5 vertical flat-bar cage straps connecting all hoops.
	strapAngles := []float64{-math.Pi * 0.45, -math.Pi * 0.22, 0, math.Pi * 0.22, math.Pi * 0.45}
	for _, ang := range strapAngles {
		sx := cageCenterX - math.Cos(ang)*cageRadius
		sz := math.Sin(ang) * cageRadius
		ms.safetyTrim.addBeam(
			mgntbVec3{sx, hoopYs[0], sz},
			mgntbVec3{sx, hoopYs[len(hoopYs)-1], sz},
			0.018, 0.036,
		)
	}
}

// mgntbAddFloodlightPod adds an industrial/sci-fi floodlight pod housing, gimbal yoke, and lens.
func mgntbAddFloodlightPod(ms *mgntbMeshSet, lit bool, cx, cy, cz, yaw, pitch, scale float64) {
	// Support yoke bracket.
	ms.steelDark.addBox(cx, cy+0.10*scale, cz, 0.10*scale, 0.18*scale, 0.10*scale)

	// Main cast-aluminum floodlight housing body.
	w := 0.42 * scale
	h := 0.22 * scale
	d := 0.20 * scale
	ms.lightHousing.addBox(cx, cy, cz, w, h, d)

	// Rear cooling fins.
	for i := -1; i <= 1; i++ {
		ms.steelDark.addBox(cx+float64(i)*0.11*scale, cy+0.02*scale, cz-d*0.56, 0.03*scale, h*0.78, 0.05*scale)
	}

	// Front reflector bezel & emissive/unlit lens facing according to pitch/yaw.
	lensTarget := ms.darkLens
	if lit {
		lensTarget = ms.glowLight
	}
	if pitch < -0.3 {
		// Downward-aimed bay floodlight lens on -Y face.
		lensTarget.addBox(cx, cy-h*0.52, cz, w*0.84, 0.03*scale, d*0.80)
	} else {
		// Forward/sign-facing lens on +Z or -Z face depending on yaw.
		dirZ := 1.0
		if math.Cos(yaw) < 0 {
			dirZ = -1.0
		}
		lensTarget.addBox(cx, cy, cz+dirZ*(d*0.52), w*0.84, h*0.76, 0.03*scale)
	}
}

// mgntbBuildCatwalkFixtures adds overhead light portals, conduit trays, junction boxes, and bay sign.
func mgntbBuildCatwalkFixtures(ms *mgntbMeshSet, cfg mgntbConfig, rng *mgntbRNG, leftX, rightX, deckUndersideY, deckTopY, trussDepth float64) {
	portalTopY := deckTopY + 2.35
	halfW := cfg.width * 0.5

	// Overhead steel portal arches carrying downward floodlight pods.
	numPortals := 3
	if cfg.span >= 13.0 {
		numPortals = 4
	}
	for i := 0; i < numPortals; i++ {
		frac := float64(i+1) / float64(numPortals+1)
		px := leftX + (rightX-leftX)*frac
		for _, sz := range []float64{-1.0, 1.0} {
			ms.steelDark.addBeam(
				mgntbVec3{px, deckTopY, sz * halfW},
				mgntbVec3{px, portalTopY, sz * halfW},
				0.075, 0.075,
			)
		}
		ms.steelDark.addBox(px, portalTopY, 0, 0.09, 0.09, cfg.width+0.12)

		// Downward industrial floodlight pod centered on the portal.
		mgntbAddFloodlightPod(ms, cfg.lit, px, portalTopY-0.14, 0, 0, -1.0, 0.95)
	}

	// Overhead power conduit pipe running along the top of the portals.
	if numPortals >= 2 {
		x0 := leftX + (rightX-leftX)/float64(numPortals+1)
		x1 := leftX + (rightX-leftX)*float64(numPortals)/float64(numPortals+1)
		ms.cableRubber.addCylinder(
			mgntbVec3{x0, portalTopY + 0.08, -halfW * 0.35},
			mgntbVec3{x1, portalTopY + 0.08, -halfW * 0.35},
			0.032, 0.032, 8,
		)
	}

	// Underside utility cable tray & parallel industrial piping slung beneath -Z edge.
	pipeY := deckUndersideY - 0.16
	for p := 0; p < 2; p++ {
		pz := -halfW + 0.24 + float64(p)*0.16
		ms.cableRubber.addCylinder(
			mgntbVec3{leftX, pipeY, pz},
			mgntbVec3{rightX, pipeY, pz},
			0.048, 0.048, 10,
		)
	}

	// Side-mounted factory bay identification placard on +Z side of the girder.
	signW := math.Min(2.4, cfg.span*0.24)
	signH := 0.72
	signY := deckUndersideY + 0.38
	signZ := halfW + 0.10
	ms.signBoard.addBox(0, signY, signZ, signW, signH, 0.05)
	// Raised safety border & procedural bay-number graphic bars.
	ms.safetyTrim.addBox(0, signY+signH*0.5-0.03, signZ+0.03, signW, 0.05, 0.02)
	ms.safetyTrim.addBox(0, signY-signH*0.5+0.03, signZ+0.03, signW, 0.05, 0.02)
	numBars := 3 + rng.intn(3)
	for b := 0; b < numBars; b++ {
		bx := -signW*0.34 + float64(b)*(signW*0.68/float64(numBars))
		bw := rng.rangeF(0.18, 0.32)
		ms.signGraphic.addBox(bx, signY+0.05, signZ+0.035, bw, 0.18, 0.02)
	}

	// Electrical junction box mounted on the right tower inner face.
	ms.lightHousing.addBox(rightX-0.55, deckTopY+0.68, -halfW+0.06, 0.34, 0.42, 0.18)
}

// mgntbBuildHighwayFixtures builds overhead highway reflective direction signboards,
// rear sign mounting purlins, toll/ETC lane sensors, and front sign illumination floodlights.
func mgntbBuildHighwayFixtures(ms *mgntbMeshSet, cfg mgntbConfig, rng *mgntbRNG, leftX, rightX, deckUndersideY, deckTopY, trussDepth float64) {
	halfW := cfg.width * 0.5
	signZ := halfW + 0.18
	signCenterY := deckUndersideY + trussDepth*0.54
	signH := math.Max(1.75, trussDepth*1.08)

	// Decide 2 or 3 overhead lane signboards based on span.
	numSigns := 2
	if cfg.span >= 14.5 {
		numSigns = 3
	}
	usableSpan := (rightX - leftX) - 1.6
	gap := 0.45
	signW := (usableSpan - gap*float64(numSigns-1)) / float64(numSigns)
	if signW > 4.6 {
		signW = 4.6
	}
	totalSignsW := signW*float64(numSigns) + gap*float64(numSigns-1)
	startX := -totalSignsW * 0.5

	for i := 0; i < numSigns; i++ {
		sx := startX + signW*0.5 + float64(i)*(signW+gap)

		// Main reflective green signboard panel.
		ms.signBoard.addBox(sx, signCenterY, signZ, signW, signH, 0.07)

		// Rear vertical C-channel mounting purlins clamping sign to front truss face.
		for _, pf := range []float64{-0.32, 0.32} {
			px := sx + pf*signW
			ms.steelDark.addBox(px, signCenterY, signZ-0.09, 0.08, signH+0.16, 0.12)
		}

		// Crisp white raised border frame around signboard perimeter.
		borderT := 0.065
		ms.signGraphic.addBox(sx, signCenterY+signH*0.5-borderT*0.5, signZ+0.042, signW-0.06, borderT, 0.018)
		ms.signGraphic.addBox(sx, signCenterY-signH*0.5+borderT*0.5, signZ+0.042, signW-0.06, borderT, 0.018)
		ms.signGraphic.addBox(sx-signW*0.5+borderT*0.5, signCenterY, signZ+0.042, borderT, signH-0.06, 0.018)
		ms.signGraphic.addBox(sx+signW*0.5-borderT*0.5, signCenterY, signZ+0.042, borderT, signH-0.06, 0.018)

		// Route shield badge + 2 rows of highway text graphic relief bars.
		shieldX := sx - signW*0.30
		ms.signGraphic.addBox(shieldX, signCenterY+signH*0.20, signZ+0.045, signW*0.18, signH*0.24, 0.02)
		row1W := signW * rng.rangeF(0.42, 0.56)
		row2W := signW * rng.rangeF(0.36, 0.52)
		ms.signGraphic.addBox(sx+signW*0.10, signCenterY+signH*0.22, signZ+0.045, row1W, signH*0.11, 0.02)
		ms.signGraphic.addBox(sx+signW*0.04, signCenterY+signH*0.02, signZ+0.045, row2W, signH*0.11, 0.02)

		// Downward-pointing lane directional arrow at bottom center of each signboard.
		arrowY := signCenterY - signH*0.25
		ms.signGraphic.addBox(sx, arrowY+0.06, signZ+0.045, 0.12, 0.24, 0.02)
		ms.signGraphic.addBeam(
			mgntbVec3{sx - 0.18, arrowY + 0.02, signZ + 0.045},
			mgntbVec3{sx, arrowY - 0.14, signZ + 0.045},
			0.08, 0.02,
		)
		ms.signGraphic.addBeam(
			mgntbVec3{sx + 0.18, arrowY + 0.02, signZ + 0.045},
			mgntbVec3{sx, arrowY - 0.14, signZ + 0.045},
			0.08, 0.02,
		)

		// Front cantilevered luminaire arms + floodlight pods illuminating the signboard.
		lightY := signCenterY - signH*0.5 - 0.14
		lightZ := signZ + 0.92
		for _, lf := range []float64{-0.26, 0.26} {
			lx := sx + lf*signW
			ms.steelDark.addBeam(
				mgntbVec3{lx, deckUndersideY + 0.12, halfW},
				mgntbVec3{lx, lightY, lightZ},
				0.055, 0.055,
			)
			mgntbAddFloodlightPod(ms, cfg.lit, lx, lightY+0.06, lightZ, math.Pi, 0, 0.85)
		}

		// Overhead ETC / toll lane transponder sensor housing slung below the signboard.
		ms.cableRubber.addBox(sx, deckUndersideY-0.18, halfW*0.35, 0.56, 0.20, 0.36)
		if cfg.lit {
			ms.glowBeacon.addBox(sx, deckUndersideY-0.29, halfW*0.35+0.12, 0.22, 0.04, 0.06)
		} else {
			ms.darkLens.addBox(sx, deckUndersideY-0.29, halfW*0.35+0.12, 0.22, 0.04, 0.06)
		}
	}
}

// mgntbBuildHangarFixtures builds sci-fi hangar bay retractable boarding bridge actuators,
// cantilevered docking bumper collar, overhead gimbal floodlight pods, and deck guide strips.
func mgntbBuildHangarFixtures(ms *mgntbMeshSet, cfg mgntbConfig, rng *mgntbRNG, leftX, rightX, towerLenX, deckUndersideY, deckTopY, trussDepth float64) {
	halfW := cfg.width * 0.5
	upperY := deckUndersideY + trussDepth

	// Cantilevered retractable boarding nose extending from the center of the +Z face.
	extLen := math.Max(1.35, cfg.width*0.65)
	extW := math.Min(3.4, cfg.span*0.32)
	extCenterZ := halfW + extLen*0.5

	// Telescoping deck floor & armored side shrouds.
	ms.grating.addBox(0, deckTopY-0.04, extCenterZ, extW-0.18, 0.08, extLen)
	for _, sx := range []float64{-1.0, 1.0} {
		ms.steelPrimary.addBox(sx*(extW*0.5), deckTopY+0.55, extCenterZ, 0.14, 1.15, extLen)
		// Hazard orange stripes on retractable shroud flanks.
		ms.safetyTrim.addBox(sx*(extW*0.5+0.08), deckTopY+0.35, extCenterZ, 0.03, 0.16, extLen*0.86)
	}
	// Overhead canopy hood over the retractable boarding bridge.
	ms.steelPrimary.addBox(0, upperY+0.04, extCenterZ, extW+0.12, 0.14, extLen+0.08)

	// Rubberized docking bumper collar at the front tip (+Z).
	tipZ := halfW + extLen + 0.08
	ms.cableRubber.addBox(0, deckTopY-0.02, tipZ, extW+0.14, 0.18, 0.16)
	ms.cableRubber.addBox(0, upperY+0.04, tipZ, extW+0.14, 0.18, 0.16)
	for _, sx := range []float64{-1.0, 1.0} {
		ms.cableRubber.addBox(sx*(extW*0.5+0.02), (deckTopY+upperY)*0.5, tipZ, 0.18, upperY-deckTopY, 0.16)
	}

	// Twin chrome hydraulic retraction actuator cylinders beneath the boarding nose.
	for _, sx := range []float64{-1.0, 1.0} {
		ax := sx * (extW*0.5 - 0.25)
		ms.steelDark.addCylinder(
			mgntbVec3{ax, deckUndersideY - 0.12, halfW - 0.45},
			mgntbVec3{ax, deckUndersideY - 0.12, halfW + extLen*0.48},
			0.075, 0.075, 10,
		)
		ms.chrome.addCylinder(
			mgntbVec3{ax, deckUndersideY - 0.12, halfW + extLen*0.48},
			mgntbVec3{ax, deckUndersideY - 0.12, halfW + extLen*0.92},
			0.048, 0.048, 10,
		)
	}

	// Overhead hangar bay floodlight pod array along the top truss chord + underside apron spots.
	numPods := 4
	if cfg.span >= 14.0 {
		numPods = 5
	}
	for i := 0; i < numPods; i++ {
		frac := float64(i+1) / float64(numPods+1)
		px := leftX + (rightX-leftX)*frac
		// Top floodlight pod aimed forward/down into the hangar bay.
		mgntbAddFloodlightPod(ms, cfg.lit, px, upperY+0.26, halfW-0.08, 0, 0, 1.10)
		// Underside downward bay apron floodlight pod.
		mgntbAddFloodlightPod(ms, cfg.lit, px, deckUndersideY-0.20, 0, 0, -1.0, 0.90)
	}

	// Illuminated deck-level sci-fi guide light strips along both sides of the bridge walkway.
	stripTarget := ms.darkLens
	if cfg.lit {
		stripTarget = ms.glowLight
	}
	totalLen := (rightX - leftX) + towerLenX - 0.4
	for _, sz := range []float64{-1.0, 1.0} {
		stripTarget.addBox(0, deckTopY+0.18, sz*(halfW-0.09), totalLen, 0.045, 0.025)
	}

	// Bay identification placard on front upper fascia with deterministic code bars.
	ms.signBoard.addBox(0, upperY+0.04, tipZ+0.09, extW*0.62, 0.34, 0.04)
	numGlyphs := 4 + rng.intn(3)
	for g := 0; g < numGlyphs; g++ {
		gx := -extW*0.22 + float64(g)*(extW*0.44/float64(numGlyphs))
		ms.signGraphic.addBox(gx, upperY+0.04, tipZ+0.12, 0.16, 0.16, 0.02)
	}
}

func mgntbCleanVec3(v [3]float64) [3]float64 {
	var out [3]float64
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-9 {
			out[i] = 0
		} else {
			out[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return out
}

func mgntbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mgntb-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}

func mgntbWriteGLB(outPath string, opts mgntbOptions) (mgntbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgntbReport{}, errors.New("gen mesh gantrybridge: output path is required")
	}

	built, rep, err := mgntbBuild(opts)
	if err != nil {
		return mgntbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgntbReport{}, fmt.Errorf("gen mesh gantrybridge: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgntbReport{}, fmt.Errorf("gen mesh gantrybridge: mkdir: %w", err)
	}
	if err := mgntbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgntbReport{}, fmt.Errorf("gen mesh gantrybridge: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
