package meshsp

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

var MeshspaceprobeCommand = &clikit.Command{
	Name:    "meshspaceprobe",
	Summary: "Generate procedural deep-space satellite and planetary reconnaissance probe GLBs (voyager, orbiter, recon)",
	Define:  mspcbDefine,
}

const (
	mspcbDefaultStyle    = "voyager"
	mspcbDefaultMaterial = "nasa"
	mspcbDefaultLit      = true
	mspcbDefaultSeed     = int64(1)
)

type mspcbOptions struct {
	Style    string
	Material string
	Span     float64
	Diameter float64
	Height   float64
	Lit      bool
	Seed     int64
}

type mspcbReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Span        float64    `json:"span"`
	Diameter    float64    `json:"diameter"`
	Height      float64    `json:"height"`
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

type mspcbResult struct {
	clikit.Result
	mspcbReport
}

func mspcbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		span     float64
		diameter float64
		height   float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mspcbDefaultStyle, "space probe `style`: voyager, orbiter, or recon")
	fs.StringVar(&material, "material", mspcbDefaultMaterial, "surface `material` preset: nasa, stealth, scientific, or weathered")
	fs.Float64Var(&span, "span", 0, "overall wing or boom `span` in meters (0 uses style default)")
	fs.Float64Var(&diameter, "diameter", 0, "primary dish or spherical hull `diameter` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall spacecraft `height` in meters (0 uses style default)")
	fs.BoolVar(&lit, "lit", mspcbDefaultLit, "enable glowing telemetry beacons, optical sensor rings, and propulsion accents")
	fs.Int64Var(&seed, "seed", mspcbDefaultSeed, "deterministic PRNG `seed` for MLI foil facets and micro-details")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh spaceprobe takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh spaceprobe needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mspcbValidStyle(style) {
			return clikit.Usagef("-style must be voyager, orbiter, or recon, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if !mspcbValidMaterial(material) {
			return clikit.Usagef("-material must be nasa, stealth, scientific, or weathered, got %q", material)
		}

		if math.IsNaN(span) || math.IsInf(span, 0) || span < 0 {
			return clikit.Usagef("-span must be finite and >= 0, got %v", span)
		}
		if math.IsNaN(diameter) || math.IsInf(diameter, 0) || diameter < 0 {
			return clikit.Usagef("-diameter must be finite and >= 0, got %v", diameter)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := mspcbOptions{
			Style:    style,
			Material: material,
			Span:     span,
			Diameter: diameter,
			Height:   height,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mspcbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mspcbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshspaceprobe"},
			mspcbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, span=%.2fm, diameter=%.2fm, height=%.2fm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Span, rep.Diameter, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mspcbValidStyle(s string) bool {
	switch s {
	case "voyager", "orbiter", "recon":
		return true
	default:
		return false
	}
}

func mspcbValidMaterial(m string) bool {
	switch m {
	case "nasa", "stealth", "scientific", "weathered":
		return true
	default:
		return false
	}
}

func mspcbDefaultDims(style string) (span, diameter, height float64) {
	switch style {
	case "orbiter":
		return 9.60, 2.20, 3.10
	case "recon":
		return 3.20, 1.90, 2.40
	default: // voyager
		return 8.40, 3.70, 3.20
	}
}

type mspcbConfig struct {
	style    string
	material string
	span     float64
	diameter float64
	height   float64
	lit      bool
	seed     int64
}

func mspcbResolveConfig(opts mspcbOptions) (mspcbConfig, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mspcbDefaultStyle
	}
	if !mspcbValidStyle(style) {
		return mspcbConfig{}, fmt.Errorf("gen mesh spaceprobe: unknown style %q", style)
	}

	mat := strings.ToLower(strings.TrimSpace(opts.Material))
	if mat == "" {
		mat = mspcbDefaultMaterial
	}
	if !mspcbValidMaterial(mat) {
		return mspcbConfig{}, fmt.Errorf("gen mesh spaceprobe: unknown material preset %q", mat)
	}

	dSpan, dDiam, dHeight := mspcbDefaultDims(style)
	span := opts.Span
	if span == 0 {
		span = dSpan
	}
	diam := opts.Diameter
	if diam == 0 {
		diam = dDiam
	}
	height := opts.Height
	if height == 0 {
		height = dHeight
	}

	if math.IsNaN(span) || math.IsInf(span, 0) || span <= 0 {
		return mspcbConfig{}, fmt.Errorf("gen mesh spaceprobe: invalid span %v", span)
	}
	if math.IsNaN(diam) || math.IsInf(diam, 0) || diam <= 0 {
		return mspcbConfig{}, fmt.Errorf("gen mesh spaceprobe: invalid diameter %v", diam)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
		return mspcbConfig{}, fmt.Errorf("gen mesh spaceprobe: invalid height %v", height)
	}

	// Clamp minimum practical dimensions so spacecraft sub-assemblies remain well-formed.
	if span < 1.20 {
		span = 1.20
	}
	if diam < 0.80 {
		diam = 0.80
	}
	if height < 0.90 {
		height = 0.90
	}

	return mspcbConfig{
		style:    style,
		material: mat,
		span:     span,
		diameter: diam,
		height:   height,
		lit:      opts.Lit,
		seed:     opts.Seed,
	}, nil
}

// mspcbRNG is a deterministic SplitMix64 PRNG.
type mspcbRNG struct {
	state uint64
}

func mspcbNewRNG(seed int64) *mspcbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mspcbRNG{state: s}
}

func (r *mspcbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mspcbRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mspcbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mspcbVec3 struct {
	x, y, z float64
}

func mspcbAdd(a, b mspcbVec3) mspcbVec3           { return mspcbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mspcbSub(a, b mspcbVec3) mspcbVec3           { return mspcbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mspcbScale(a mspcbVec3, s float64) mspcbVec3 { return mspcbVec3{a.x * s, a.y * s, a.z * s} }

func mspcbCross(a, b mspcbVec3) mspcbVec3 {
	return mspcbVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mspcbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mspcbUnit(a mspcbVec3) mspcbVec3 {
	nx, ny, nz := mspcbNormalize3(a.x, a.y, a.z)
	return mspcbVec3{nx, ny, nz}
}

func mspcbLen(a mspcbVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mspcbOrthoBasis(axis mspcbVec3) (mspcbVec3, mspcbVec3, mspcbVec3) {
	w := mspcbUnit(axis)
	ref := mspcbVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mspcbVec3{1, 0, 0}
	}
	u := mspcbUnit(mspcbCross(ref, w))
	v := mspcbUnit(mspcbCross(w, u))
	return u, v, w
}

// mspcbSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mspcbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mspcbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mspcbNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mspcbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mspcbSubmesh) addFlatTri(a, b, c mspcbVec3, ua, va, ub, vb, uc, vc float64) {
	n := mspcbUnit(mspcbCross(mspcbSub(b, a), mspcbSub(c, a)))
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, ua, va)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, ub, vb)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, uc, vc)
	m.addTri(ia, ib, ic)
}

func (m *mspcbSubmesh) addQuad(a, b, c, d, n mspcbVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with extents (sx, sy, sz).
func (m *mspcbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mspcbVec3{x0, y0, z1}, mspcbVec3{x1, y0, z1}, mspcbVec3{x1, y1, z1}, mspcbVec3{x0, y1, z1}, mspcbVec3{0, 0, 1}, 0, 0, sx, sy)
	// -Z back
	m.addQuad(mspcbVec3{x1, y0, z0}, mspcbVec3{x0, y0, z0}, mspcbVec3{x0, y1, z0}, mspcbVec3{x1, y1, z0}, mspcbVec3{0, 0, -1}, 0, 0, sx, sy)
	// +X right
	m.addQuad(mspcbVec3{x1, y0, z1}, mspcbVec3{x1, y0, z0}, mspcbVec3{x1, y1, z0}, mspcbVec3{x1, y1, z1}, mspcbVec3{1, 0, 0}, 0, 0, sz, sy)
	// -X left
	m.addQuad(mspcbVec3{x0, y0, z0}, mspcbVec3{x0, y0, z1}, mspcbVec3{x0, y1, z1}, mspcbVec3{x0, y1, z0}, mspcbVec3{-1, 0, 0}, 0, 0, sz, sy)
	// +Y top
	m.addQuad(mspcbVec3{x0, y1, z1}, mspcbVec3{x1, y1, z1}, mspcbVec3{x1, y1, z0}, mspcbVec3{x0, y1, z0}, mspcbVec3{0, 1, 0}, 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(mspcbVec3{x0, y0, z0}, mspcbVec3{x1, y0, z0}, mspcbVec3{x1, y0, z1}, mspcbVec3{x0, y0, z1}, mspcbVec3{0, -1, 0}, 0, 0, sx, sz)
}

// addBeam appends an oriented rectangular beam from p0 to p1 with cross-section (width, height).
func (m *mspcbSubmesh) addBeam(p0, p1 mspcbVec3, width, height float64) {
	axis := mspcbSub(p1, p0)
	length := mspcbLen(axis)
	if length < 1e-6 || width <= 1e-6 || height <= 1e-6 {
		return
	}
	u, v, w := mspcbOrthoBasis(axis)
	hu := mspcbScale(u, width*0.5)
	hv := mspcbScale(v, height*0.5)

	c00 := mspcbSub(mspcbSub(p0, hu), hv)
	c10 := mspcbSub(mspcbAdd(p0, hu), hv)
	c11 := mspcbAdd(mspcbAdd(p0, hu), hv)
	c01 := mspcbAdd(mspcbSub(p0, hu), hv)

	d00 := mspcbSub(mspcbSub(p1, hu), hv)
	d10 := mspcbSub(mspcbAdd(p1, hu), hv)
	d11 := mspcbAdd(mspcbAdd(p1, hu), hv)
	d01 := mspcbAdd(mspcbSub(p1, hu), hv)

	negU := mspcbScale(u, -1)
	negV := mspcbScale(v, -1)
	negW := mspcbScale(w, -1)

	m.addQuad(c00, c10, d10, d00, negV, 0, 0, width, length)
	m.addQuad(c10, c11, d11, d10, u, 0, 0, height, length)
	m.addQuad(c11, c01, d01, d11, v, 0, 0, width, length)
	m.addQuad(c01, c00, d00, d01, negU, 0, 0, height, length)
	m.addQuad(c01, c11, c10, c00, negW, 0, 0, width, height)
	m.addQuad(d00, d10, d11, d01, w, 0, 0, width, height)
}

// addFrameBox appends an oriented box centered at center with orthonormal axes (u, v, w) and extents (su, sv, sw).
func (m *mspcbSubmesh) addFrameBox(center, u, v, w mspcbVec3, su, sv, sw float64) {
	if su <= 1e-6 || sv <= 1e-6 || sw <= 1e-6 {
		return
	}
	u = mspcbUnit(u)
	v = mspcbUnit(v)
	w = mspcbUnit(w)
	hu := mspcbScale(u, su*0.5)
	hv := mspcbScale(v, sv*0.5)
	hw := mspcbScale(w, sw*0.5)

	p := func(suSign, svSign, swSign float64) mspcbVec3 {
		out := center
		out = mspcbAdd(out, mspcbScale(hu, suSign))
		out = mspcbAdd(out, mspcbScale(hv, svSign))
		out = mspcbAdd(out, mspcbScale(hw, swSign))
		return out
	}

	negU := mspcbScale(u, -1)
	negV := mspcbScale(v, -1)
	negW := mspcbScale(w, -1)

	// +w
	m.addQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), w, 0, 0, su, sv)
	// -w
	m.addQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), negW, 0, 0, su, sv)
	// +u
	m.addQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), u, 0, 0, sw, sv)
	// -u
	m.addQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), negU, 0, 0, sw, sv)
	// +v
	m.addQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), v, 0, 0, su, sw)
	// -v
	m.addQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), negV, 0, 0, su, sw)
}

// addCylinder appends a closed frustum/cylinder from p0 (radius r0) to p1 (radius r1).
func (m *mspcbSubmesh) addCylinder(p0, p1 mspcbVec3, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	axis := mspcbSub(p1, p0)
	length := mspcbLen(axis)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	u, v, w := mspcbOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mspcbAdd(mspcbScale(u, ca), mspcbScale(v, sa))
		n := mspcbUnit(mspcbAdd(radial, mspcbScale(w, slope)))

		v0 := mspcbAdd(p0, mspcbScale(radial, r0))
		v1 := mspcbAdd(p1, mspcbScale(radial, r1))
		ring0[i] = m.addVertex(v0.x, v0.y, v0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = m.addVertex(v1.x, v1.y, v1.z, n.x, n.y, n.z, t, length)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	// Bottom cap at p0 (normal -w)
	if r0 > 1e-6 {
		negW := mspcbScale(w, -1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, negW.x, negW.y, negW.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mspcbAdd(mspcbScale(u, ca), mspcbScale(v, sa))
			pt := mspcbAdd(p0, mspcbScale(radial, r0))
			capRing[i] = m.addVertex(pt.x, pt.y, pt.z, negW.x, negW.y, negW.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}

	// Top cap at p1 (normal +w)
	if r1 > 1e-6 {
		cIdx := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mspcbAdd(mspcbScale(u, ca), mspcbScale(v, sa))
			pt := mspcbAdd(p1, mspcbScale(radial, r1))
			capRing[i] = m.addVertex(pt.x, pt.y, pt.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

// addFacetedMLIPrism appends a vertical N-sided prism with subdivided crinkled gold-foil MLI facets.
func (m *mspcbSubmesh) addFacetedMLIPrism(cx, y0, y1, cz, r0, r1 float64, sides, rings int, crinkle float64, rng *mspcbRNG) {
	if sides < 3 || y1-y0 <= 1e-6 {
		return
	}
	if rings < 1 {
		rings = 1
	}

	// Build vertex grid with deterministic radial crinkle on interior vertices.
	grid := make([][]mspcbVec3, rings+1)
	for j := 0; j <= rings; j++ {
		ty := float64(j) / float64(rings)
		y := y0 + (y1-y0)*ty
		r := r0 + (r1-r0)*ty
		grid[j] = make([]mspcbVec3, sides)
		for i := 0; i < sides; i++ {
			ang := float64(i) / float64(sides) * 2 * math.Pi
			jitter := 0.0
			if crinkle > 0 && rng != nil && j > 0 && j < rings {
				jitter = rng.rangeF(-crinkle, crinkle)
			}
			rr := r + jitter
			grid[j][i] = mspcbVec3{cx + rr*math.Cos(ang), y, cz + rr*math.Sin(ang)}
		}
	}

	// Emit flat-shaded triangulated facets (with center vertex on each panel for authentic crinkled foil).
	for j := 0; j < rings; j++ {
		v0 := float64(j) / float64(rings)
		v1 := float64(j+1) / float64(rings)
		vm := 0.5 * (v0 + v1)
		for i := 0; i < sides; i++ {
			ni := (i + 1) % sides
			u0 := float64(i) / float64(sides)
			u1 := float64(i+1) / float64(sides)
			um := 0.5 * (u0 + u1)

			a := grid[j][i]
			b := grid[j][ni]
			c := grid[j+1][ni]
			d := grid[j+1][i]

			mid := mspcbVec3{
				x: 0.25 * (a.x + b.x + c.x + d.x),
				y: 0.25 * (a.y + b.y + c.y + d.y),
				z: 0.25 * (a.z + b.z + c.z + d.z),
			}
			if crinkle > 0 && rng != nil {
				outDir := mspcbUnit(mspcbVec3{mid.x - cx, 0, mid.z - cz})
				mid = mspcbAdd(mid, mspcbScale(outDir, rng.rangeF(-crinkle*1.3, crinkle*1.3)))
			}

			// Winding outward (CCW viewed from outside).
			m.addFlatTri(a, d, mid, u0, v0, u0, v1, um, vm)
			m.addFlatTri(d, c, mid, u0, v1, u1, v1, um, vm)
			m.addFlatTri(c, b, mid, u1, v1, u1, v0, um, vm)
			m.addFlatTri(b, a, mid, u1, v0, u0, v0, um, vm)
		}
	}

	// Bottom cap (normal -Y) and top cap (normal +Y).
	botCenter := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	topCenter := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	botRing := make([]uint32, sides+1)
	topRing := make([]uint32, sides+1)
	for i := 0; i <= sides; i++ {
		idx := i % sides
		ang := float64(idx) / float64(sides) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		pb := grid[0][idx]
		pt := grid[rings][idx]
		botRing[i] = m.addVertex(pb.x, pb.y, pb.z, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		topRing[i] = m.addVertex(pt.x, pt.y, pt.z, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < sides; i++ {
		m.addTri(botCenter, botRing[i], botRing[i+1])
		m.addTri(topCenter, topRing[i+1], topRing[i])
	}
}

// addEllipsoid appends an axis-aligned ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (m *mspcbSubmesh) addEllipsoid(cx, cy, cz, rx, ry, rz float64, stacks, slices int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 {
		return
	}
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}
	grid := make([][]uint32, stacks+1)
	for j := 0; j <= stacks; j++ {
		v := float64(j) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[j] = make([]uint32, slices+1)
		for i := 0; i <= slices; i++ {
			u := float64(i) / float64(slices)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dx, dy, dz := sp*ct, cp, sp*st
			px, py, pz := cx+rx*dx, cy+ry*dy, cz+rz*dz
			nx, ny, nz := dx/rx, dy/ry, dz/rz
			grid[j][i] = m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for j := 0; j < stacks; j++ {
		for i := 0; i < slices; i++ {
			a := grid[j][i]
			b := grid[j+1][i]
			c := grid[j+1][i+1]
			d := grid[j][i+1]
			if j > 0 {
				m.addTri(a, d, c)
			}
			if j < stacks-1 {
				m.addTri(a, c, b)
			}
		}
	}
}

// addTorus appends a torus centered at center with symmetry axis normal, majorR, minorR.
func (m *mspcbSubmesh) addTorus(center, normal mspcbVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	u, v, w := mspcbOrthoBasis(normal)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		a := tu * 2 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		radial := mspcbAdd(mspcbScale(u, ca), mspcbScale(v, sa))
		ringCenter := mspcbAdd(center, mspcbScale(radial, majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			b := tv * 2 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			n := mspcbAdd(mspcbScale(radial, cb), mspcbScale(w, sb))
			pt := mspcbAdd(ringCenter, mspcbScale(n, minorR))
			grid[i][j] = m.addVertex(pt.x, pt.y, pt.z, n.x, n.y, n.z, tu, tv)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

// addParabolicDish appends a solid thick parabolic reflector shell centered at vertex, opening along axis,
// with rim radius R, dish depth D, and shell thickness T.
func (m *mspcbSubmesh) addParabolicDish(vertex, axis mspcbVec3, radius, depth, thickness float64, rings, segs int) {
	if radius <= 1e-6 || depth <= 1e-6 || thickness <= 1e-6 {
		return
	}
	if rings < 4 {
		rings = 4
	}
	if segs < 12 {
		segs = 12
	}
	u, v, w := mspcbOrthoBasis(axis)

	// Paraboloid: h(r) = depth * (r/radius)^2, dh/dr = 2*depth*r / radius^2.
	front := make([][]uint32, rings+1)
	back := make([][]uint32, rings+1)
	for j := 0; j <= rings; j++ {
		tr := float64(j) / float64(rings)
		r := radius * tr
		h := depth * tr * tr
		dhdr := 2.0 * depth * r / (radius * radius)

		front[j] = make([]uint32, segs+1)
		back[j] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			tu := float64(i) / float64(segs)
			ang := tu * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mspcbAdd(mspcbScale(u, ca), mspcbScale(v, sa))

			// Front concave normal points inward-and-up along +w - dhdr*radial.
			nFront := mspcbUnit(mspcbSub(w, mspcbScale(radial, dhdr)))
			nBack := mspcbScale(nFront, -1)

			pFront := mspcbAdd(mspcbAdd(vertex, mspcbScale(radial, r)), mspcbScale(w, h))
			pBack := mspcbAdd(pFront, mspcbScale(nBack, thickness))

			front[j][i] = m.addVertex(pFront.x, pFront.y, pFront.z, nFront.x, nFront.y, nFront.z, tu, tr)
			back[j][i] = m.addVertex(pBack.x, pBack.y, pBack.z, nBack.x, nBack.y, nBack.z, tu, tr)
		}
	}

	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			// Front concave face (normals toward +w)
			m.addTri(front[j][i], front[j+1][i], front[j+1][i+1])
			m.addTri(front[j][i], front[j+1][i+1], front[j][i+1])

			// Back convex face (normals toward -w)
			m.addTri(back[j][i], back[j+1][i+1], back[j+1][i])
			m.addTri(back[j][i], back[j][i+1], back[j+1][i+1])
		}
	}

	// Rim stitch connecting front[rings] and back[rings].
	for i := 0; i < segs; i++ {
		tu0 := float64(i) / float64(segs)
		tu1 := float64(i+1) / float64(segs)
		a0, a1 := tu0*2*math.Pi, tu1*2*math.Pi
		rad0 := mspcbAdd(mspcbScale(u, math.Cos(a0)), mspcbScale(v, math.Sin(a0)))
		rad1 := mspcbAdd(mspcbScale(u, math.Cos(a1)), mspcbScale(v, math.Sin(a1)))
		dhdr := 2.0 * depth / radius
		nF0 := mspcbUnit(mspcbSub(w, mspcbScale(rad0, dhdr)))
		nF1 := mspcbUnit(mspcbSub(w, mspcbScale(rad1, dhdr)))

		pf0 := mspcbAdd(mspcbAdd(vertex, mspcbScale(rad0, radius)), mspcbScale(w, depth))
		pf1 := mspcbAdd(mspcbAdd(vertex, mspcbScale(rad1, radius)), mspcbScale(w, depth))
		pb0 := mspcbSub(pf0, mspcbScale(nF0, thickness))
		pb1 := mspcbSub(pf1, mspcbScale(nF1, thickness))
		nRim := mspcbUnit(mspcbAdd(rad0, rad1))
		m.addQuad(pb0, pb1, pf1, pf0, nRim, tu0, 0, tu1, 1)
	}
}

// mspcbMeshSet holds one submesh per PBR material slot.
type mspcbMeshSet struct {
	goldFoil     *mspcbSubmesh
	dishCeramic  *mspcbSubmesh
	titanium     *mspcbSubmesh
	darkCarbon   *mspcbSubmesh
	solarSilicon *mspcbSubmesh
	copperAccent *mspcbSubmesh
	radiator     *mspcbSubmesh
	opticalGlass *mspcbSubmesh
	beaconGlow   *mspcbSubmesh
	sensorGlow   *mspcbSubmesh
	thermalGlow  *mspcbSubmesh
}

func mspcbNewMeshSet() *mspcbMeshSet {
	return &mspcbMeshSet{
		goldFoil:     &mspcbSubmesh{},
		dishCeramic:  &mspcbSubmesh{},
		titanium:     &mspcbSubmesh{},
		darkCarbon:   &mspcbSubmesh{},
		solarSilicon: &mspcbSubmesh{},
		copperAccent: &mspcbSubmesh{},
		radiator:     &mspcbSubmesh{},
		opticalGlass: &mspcbSubmesh{},
		beaconGlow:   &mspcbSubmesh{},
		sensorGlow:   &mspcbSubmesh{},
		thermalGlow:  &mspcbSubmesh{},
	}
}

func (ms *mspcbMeshSet) all() []*mspcbSubmesh {
	return []*mspcbSubmesh{
		ms.goldFoil,
		ms.dishCeramic,
		ms.titanium,
		ms.darkCarbon,
		ms.solarSilicon,
		ms.copperAccent,
		ms.radiator,
		ms.opticalGlass,
		ms.beaconGlow,
		ms.sensorGlow,
		ms.thermalGlow,
	}
}

type mspcbPalette struct {
	goldFoil      math3d.Vec4
	goldRough     float32
	goldMetal     float32
	dishCeramic   math3d.Vec4
	dishRough     float32
	dishMetal     float32
	titanium      math3d.Vec4
	titaniumRough float32
	darkCarbon    math3d.Vec4
	solarSilicon  math3d.Vec4
	copperAccent  math3d.Vec4
	radiator      math3d.Vec4
	beaconBase    math3d.Vec4
	beaconEmis    math3d.Vec3
	sensorBase    math3d.Vec4
	sensorEmis    math3d.Vec3
	thermalBase   math3d.Vec4
	thermalEmis   math3d.Vec3
}

func mspcbMaterialPalette(preset string) mspcbPalette {
	switch preset {
	case "stealth":
		return mspcbPalette{
			goldFoil:      math3d.Vec4{X: 0.22, Y: 0.20, Z: 0.16, W: 1.0}, // dark bronze-titanium thermal wrap
			goldRough:     0.42,
			goldMetal:     0.78,
			dishCeramic:   math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.21, W: 1.0}, // radar-absorbent slate
			dishRough:     0.58,
			dishMetal:     0.30,
			titanium:      math3d.Vec4{X: 0.34, Y: 0.37, Z: 0.42, W: 1.0},
			titaniumRough: 0.36,
			darkCarbon:    math3d.Vec4{X: 0.08, Y: 0.09, Z: 0.11, W: 1.0},
			solarSilicon:  math3d.Vec4{X: 0.05, Y: 0.08, Z: 0.15, W: 1.0},
			copperAccent:  math3d.Vec4{X: 0.48, Y: 0.34, Z: 0.22, W: 1.0},
			radiator:      math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.30, W: 1.0},
			beaconBase:    math3d.Vec4{X: 1.0, Y: 0.24, Z: 0.20, W: 1.0},
			beaconEmis:    math3d.Vec3{X: 2.8, Y: 0.45, Z: 0.35},
			sensorBase:    math3d.Vec4{X: 0.20, Y: 0.85, Z: 1.0, W: 1.0},
			sensorEmis:    math3d.Vec3{X: 0.40, Y: 2.0, Z: 2.8},
			thermalBase:   math3d.Vec4{X: 0.30, Y: 0.72, Z: 1.0, W: 1.0},
			thermalEmis:   math3d.Vec3{X: 0.50, Y: 1.5, Z: 2.4},
		}
	case "scientific":
		return mspcbPalette{
			goldFoil:      math3d.Vec4{X: 0.82, Y: 0.84, Z: 0.86, W: 1.0}, // silver aluminized mylar MLI
			goldRough:     0.22,
			goldMetal:     0.92,
			dishCeramic:   math3d.Vec4{X: 0.96, Y: 0.95, Z: 0.91, W: 1.0}, // warm ceramic white
			dishRough:     0.34,
			dishMetal:     0.06,
			titanium:      math3d.Vec4{X: 0.72, Y: 0.76, Z: 0.81, W: 1.0},
			titaniumRough: 0.28,
			darkCarbon:    math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.19, W: 1.0},
			solarSilicon:  math3d.Vec4{X: 0.08, Y: 0.20, Z: 0.46, W: 1.0}, // sapphire photovoltaic cells
			copperAccent:  math3d.Vec4{X: 0.86, Y: 0.49, Z: 0.24, W: 1.0},
			radiator:      math3d.Vec4{X: 0.85, Y: 0.88, Z: 0.90, W: 1.0},
			beaconBase:    math3d.Vec4{X: 0.28, Y: 1.0, Z: 0.62, W: 1.0},
			beaconEmis:    math3d.Vec3{X: 0.55, Y: 2.6, Z: 1.4},
			sensorBase:    math3d.Vec4{X: 0.32, Y: 0.88, Z: 1.0, W: 1.0},
			sensorEmis:    math3d.Vec3{X: 0.55, Y: 2.1, Z: 2.8},
			thermalBase:   math3d.Vec4{X: 1.0, Y: 0.68, Z: 0.26, W: 1.0},
			thermalEmis:   math3d.Vec3{X: 2.2, Y: 1.2, Z: 0.35},
		}
	case "weathered":
		return mspcbPalette{
			goldFoil:      math3d.Vec4{X: 0.74, Y: 0.54, Z: 0.18, W: 1.0}, // micrometeoroid-tarnished gold Kapton
			goldRough:     0.44,
			goldMetal:     0.82,
			dishCeramic:   math3d.Vec4{X: 0.82, Y: 0.79, Z: 0.73, W: 1.0}, // dust-weathered off-white
			dishRough:     0.62,
			dishMetal:     0.08,
			titanium:      math3d.Vec4{X: 0.52, Y: 0.53, Z: 0.54, W: 1.0},
			titaniumRough: 0.48,
			darkCarbon:    math3d.Vec4{X: 0.14, Y: 0.13, Z: 0.12, W: 1.0},
			solarSilicon:  math3d.Vec4{X: 0.08, Y: 0.12, Z: 0.22, W: 1.0},
			copperAccent:  math3d.Vec4{X: 0.64, Y: 0.42, Z: 0.24, W: 1.0},
			radiator:      math3d.Vec4{X: 0.62, Y: 0.61, Z: 0.58, W: 1.0},
			beaconBase:    math3d.Vec4{X: 1.0, Y: 0.72, Z: 0.24, W: 1.0},
			beaconEmis:    math3d.Vec3{X: 2.4, Y: 1.45, Z: 0.35},
			sensorBase:    math3d.Vec4{X: 0.42, Y: 0.86, Z: 0.92, W: 1.0},
			sensorEmis:    math3d.Vec3{X: 0.70, Y: 1.8, Z: 2.1},
			thermalBase:   math3d.Vec4{X: 1.0, Y: 0.46, Z: 0.16, W: 1.0},
			thermalEmis:   math3d.Vec3{X: 2.2, Y: 0.85, Z: 0.22},
		}
	default: // nasa
		return mspcbPalette{
			goldFoil:      math3d.Vec4{X: 0.92, Y: 0.68, Z: 0.18, W: 1.0}, // classic Kapton gold MLI
			goldRough:     0.26,
			goldMetal:     0.92,
			dishCeramic:   math3d.Vec4{X: 0.94, Y: 0.95, Z: 0.96, W: 1.0}, // high-reflectance white thermal paint
			dishRough:     0.38,
			dishMetal:     0.06,
			titanium:      math3d.Vec4{X: 0.68, Y: 0.71, Z: 0.75, W: 1.0},
			titaniumRough: 0.30,
			darkCarbon:    math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1.0},
			solarSilicon:  math3d.Vec4{X: 0.06, Y: 0.14, Z: 0.34, W: 1.0}, // deep monocrystalline silicon blue
			copperAccent:  math3d.Vec4{X: 0.85, Y: 0.55, Z: 0.22, W: 1.0},
			radiator:      math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.83, W: 1.0},
			beaconBase:    math3d.Vec4{X: 1.0, Y: 0.30, Z: 0.16, W: 1.0},
			beaconEmis:    math3d.Vec3{X: 2.8, Y: 0.65, Z: 0.28},
			sensorBase:    math3d.Vec4{X: 0.24, Y: 0.86, Z: 1.0, W: 1.0},
			sensorEmis:    math3d.Vec3{X: 0.45, Y: 2.0, Z: 2.8},
			thermalBase:   math3d.Vec4{X: 1.0, Y: 0.54, Z: 0.18, W: 1.0},
			thermalEmis:   math3d.Vec3{X: 2.2, Y: 1.05, Z: 0.28},
		}
	}
}

// mspcbBuild constructs the complete procedural space probe scene.
func mspcbBuild(opts mspcbOptions) (*scenemodel.Built, mspcbReport, error) {
	cfg, err := mspcbResolveConfig(opts)
	if err != nil {
		return nil, mspcbReport{}, err
	}

	rng := mspcbNewRNG(cfg.seed)
	ms := mspcbNewMeshSet()

	switch cfg.style {
	case "orbiter":
		mspcbBuildOrbiter(ms, cfg, rng)
	case "recon":
		mspcbBuildRecon(ms, cfg, rng)
	default:
		mspcbBuildVoyager(ms, cfg, rng)
	}

	// Ground cleanly to y = 0.
	mspcbGroundAll(ms)

	pal := mspcbMaterialPalette(cfg.material)

	type mspcbMatDef struct {
		sub      *mspcbSubmesh
		mat      scenemodel.Material
		emissive bool
	}

	matDefs := []mspcbMatDef{
		{
			sub: ms.goldFoil,
			mat: scenemodel.Material{
				Name:      "spaceprobe_mli_gold_foil",
				BaseColor: pal.goldFoil,
				Roughness: pal.goldRough,
				Metallic:  pal.goldMetal,
			},
		},
		{
			sub: ms.dishCeramic,
			mat: scenemodel.Material{
				Name:      "spaceprobe_dish_ceramic",
				BaseColor: pal.dishCeramic,
				Roughness: pal.dishRough,
				Metallic:  pal.dishMetal,
			},
		},
		{
			sub: ms.titanium,
			mat: scenemodel.Material{
				Name:      "spaceprobe_titanium_frame",
				BaseColor: pal.titanium,
				Roughness: pal.titaniumRough,
				Metallic:  0.88,
			},
		},
		{
			sub: ms.darkCarbon,
			mat: scenemodel.Material{
				Name:      "spaceprobe_carbon_composite",
				BaseColor: pal.darkCarbon,
				Roughness: 0.56,
				Metallic:  0.24,
			},
		},
		{
			sub: ms.solarSilicon,
			mat: scenemodel.Material{
				Name:      "spaceprobe_solar_silicon",
				BaseColor: pal.solarSilicon,
				Roughness: 0.16,
				Metallic:  0.64,
			},
		},
		{
			sub: ms.copperAccent,
			mat: scenemodel.Material{
				Name:      "spaceprobe_copper_accent",
				BaseColor: pal.copperAccent,
				Roughness: 0.28,
				Metallic:  0.90,
			},
		},
		{
			sub: ms.radiator,
			mat: scenemodel.Material{
				Name:      "spaceprobe_thermal_radiator",
				BaseColor: pal.radiator,
				Roughness: 0.34,
				Metallic:  0.76,
			},
		},
		{
			sub: ms.opticalGlass,
			mat: scenemodel.Material{
				Name:        "spaceprobe_optical_lens",
				BaseColor:   math3d.Vec4{X: 0.10, Y: 0.24, Z: 0.38, W: 0.68},
				Roughness:   0.06,
				Metallic:    0.18,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub:      ms.beaconGlow,
			emissive: true,
			mat: scenemodel.Material{
				Name:      "spaceprobe_beacon_emissive",
				BaseColor: pal.beaconBase,
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive:  pal.beaconEmis,
			},
		},
		{
			sub:      ms.sensorGlow,
			emissive: true,
			mat: scenemodel.Material{
				Name:      "spaceprobe_sensor_emissive",
				BaseColor: pal.sensorBase,
				Roughness: 0.15,
				Metallic:  0.08,
				Emissive:  pal.sensorEmis,
			},
		},
		{
			sub:      ms.thermalGlow,
			emissive: true,
			mat: scenemodel.Material{
				Name:      "spaceprobe_thermal_emissive",
				BaseColor: pal.thermalBase,
				Roughness: 0.24,
				Metallic:  0.12,
				Emissive:  pal.thermalEmis,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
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
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("spaceprobe")
	if err := root.AddChild(node); err != nil {
		return nil, mspcbReport{}, fmt.Errorf("gen mesh spaceprobe: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"spaceprobe": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "spaceprobe",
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

	rep := mspcbReport{
		Style:       cfg.style,
		Material:    cfg.material,
		Span:        cfg.span,
		Diameter:    cfg.diameter,
		Height:      cfg.height,
		Lit:         cfg.lit,
		HasEmissive: hasEmissive,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mspcbCleanVec3(bMin),
		BoundsMax:   mspcbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mspcbGroundAll(ms *mspcbMeshSet) {
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shift := float32(-minY)
	for _, sub := range ms.all() {
		for i := range sub.positions {
			sub.positions[i].Y += shift
		}
	}
}

// ---------------------------------------------------------------------------
// Shared aerospace sub-assembly builders
// ---------------------------------------------------------------------------

// mspcbBuildHighGainDish builds a parabolic dish with rear radial ribs, rolled rim,
// central feed horn, tripod struts, and Cassegrain sub-reflector.
func mspcbBuildHighGainDish(ms *mspcbMeshSet, vertex, axis mspcbVec3, radius, depth float64, lit bool) {
	axis = mspcbUnit(axis)
	u, v, w := mspcbOrthoBasis(axis)
	thickness := math.Max(0.018, radius*0.022)

	// Main solid parabolic reflector shell.
	ms.dishCeramic.addParabolicDish(vertex, w, radius, depth, thickness, 10, 28)

	// Rolled outer reinforcement rim torus.
	rimCenter := mspcbAdd(vertex, mspcbScale(w, depth))
	ms.titanium.addTorus(rimCenter, w, radius, thickness*0.85, 28, 8)

	// Rear radial stiffening ribs & circular backing ring.
	backHub := mspcbSub(vertex, mspcbScale(w, thickness*1.4))
	ms.titanium.addCylinder(
		mspcbSub(vertex, mspcbScale(w, thickness*3.6)),
		mspcbSub(vertex, mspcbScale(w, thickness*0.8)),
		radius*0.24, radius*0.20, 16,
	)
	const ribCount = 8
	for i := 0; i < ribCount; i++ {
		ang := float64(i) / float64(ribCount) * 2 * math.Pi
		radial := mspcbAdd(mspcbScale(u, math.Cos(ang)), mspcbScale(v, math.Sin(ang)))
		pInner := mspcbAdd(backHub, mspcbScale(radial, radius*0.20))
		pMid := mspcbAdd(mspcbAdd(vertex, mspcbScale(radial, radius*0.62)), mspcbScale(w, depth*0.36-thickness*1.4))
		pOuter := mspcbAdd(mspcbAdd(vertex, mspcbScale(radial, radius*0.95)), mspcbScale(w, depth*0.88-thickness*1.2))
		ms.titanium.addBeam(pInner, pMid, thickness*0.7, thickness*1.1)
		ms.titanium.addBeam(pMid, pOuter, thickness*0.6, thickness*0.9)
	}
	ms.titanium.addTorus(
		mspcbAdd(vertex, mspcbScale(w, depth*0.36-thickness*1.6)),
		w, radius*0.62, thickness*0.48, 24, 6,
	)

	// Central primary waveguide feed horn protruding from dish vertex.
	hornBase := mspcbAdd(vertex, mspcbScale(w, thickness*0.1))
	hornTip := mspcbAdd(vertex, mspcbScale(w, depth*0.42))
	ms.copperAccent.addCylinder(hornBase, hornTip, radius*0.085, radius*0.055, 14)
	ms.titanium.addCylinder(hornTip, mspcbAdd(vertex, mspcbScale(w, depth*0.50)), radius*0.055, radius*0.072, 14)

	// Cassegrain sub-reflector & tripod legs.
	subCenter := mspcbAdd(vertex, mspcbScale(w, depth*1.52))
	subR := radius * 0.145
	ms.dishCeramic.addCylinder(
		mspcbSub(subCenter, mspcbScale(w, subR*0.35)),
		mspcbAdd(subCenter, mspcbScale(w, subR*0.20)),
		subR*0.42, subR, 16,
	)
	ms.titanium.addCylinder(
		mspcbAdd(subCenter, mspcbScale(w, subR*0.20)),
		mspcbAdd(subCenter, mspcbScale(w, subR*0.55)),
		subR, subR*0.55, 16,
	)
	// Low-gain dipole tip on top of sub-reflector.
	dipoleTip := mspcbAdd(subCenter, mspcbScale(w, subR*1.45))
	ms.copperAccent.addCylinder(
		mspcbAdd(subCenter, mspcbScale(w, subR*0.50)),
		dipoleTip,
		radius*0.016, radius*0.012, 10,
	)
	if lit {
		ms.beaconGlow.addEllipsoid(dipoleTip.x, dipoleTip.y, dipoleTip.z, radius*0.028, radius*0.028, radius*0.028, 8, 12)
	} else {
		ms.opticalGlass.addEllipsoid(dipoleTip.x, dipoleTip.y, dipoleTip.z, radius*0.028, radius*0.028, radius*0.028, 8, 12)
	}

	// 3 tripod struts from dish face (~66% radius) to sub-reflector rim.
	strutR := math.Max(0.012, radius*0.015)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + math.Pi/6.0
		radial := mspcbAdd(mspcbScale(u, math.Cos(ang)), mspcbScale(v, math.Sin(ang)))
		foot := mspcbAdd(mspcbAdd(vertex, mspcbScale(radial, radius*0.66)), mspcbScale(w, depth*0.66*0.66))
		top := mspcbAdd(mspcbAdd(subCenter, mspcbScale(radial, subR*0.86)), mspcbScale(w, subR*0.24))
		ms.titanium.addCylinder(foot, top, strutR, strutR*0.82, 8)
		// Foot mounting pad on dish.
		ms.darkCarbon.addCylinder(foot, mspcbAdd(foot, mspcbScale(w, strutR*1.6)), strutR*2.0, strutR*1.5, 8)
	}
}

// mspcbBuildTrussBoom appends an open triangular lattice boom from p0 to p1 with cross-bracing.
func mspcbBuildTrussBoom(ms *mspcbMeshSet, p0, p1 mspcbVec3, radius float64, bays int) {
	axis := mspcbSub(p1, p0)
	length := mspcbLen(axis)
	if length < 1e-4 || radius <= 1e-4 {
		return
	}
	if bays < 2 {
		bays = 2
	}
	u, v, w := mspcbOrthoBasis(axis)
	rodR := math.Max(0.008, radius*0.14)

	// Three longitudinal longeron rails.
	corners := make([][]mspcbVec3, bays+1)
	for b := 0; b <= bays; b++ {
		t := float64(b) / float64(bays)
		center := mspcbAdd(p0, mspcbScale(w, length*t))
		// Slight taper toward tip.
		r := radius * (1.0 - 0.18*t)
		corners[b] = make([]mspcbVec3, 3)
		for k := 0; k < 3; k++ {
			ang := float64(k) * 2 * math.Pi / 3.0
			rad := mspcbAdd(mspcbScale(u, math.Cos(ang)), mspcbScale(v, math.Sin(ang)))
			corners[b][k] = mspcbAdd(center, mspcbScale(rad, r))
		}
	}

	for k := 0; k < 3; k++ {
		ms.titanium.addCylinder(corners[0][k], corners[bays][k], rodR, rodR*0.85, 6)
	}

	for b := 0; b <= bays; b++ {
		// Triangular bulkhead frame at each bay station.
		for k := 0; k < 3; k++ {
			nk := (k + 1) % 3
			ms.titanium.addCylinder(corners[b][k], corners[b][nk], rodR*0.75, rodR*0.75, 6)
		}
		if b < bays {
			// Alternating diagonal cross-bracing.
			for k := 0; k < 3; k++ {
				nk := (k + 1) % 3
				if (b+k)%2 == 0 {
					ms.darkCarbon.addCylinder(corners[b][k], corners[b+1][nk], rodR*0.55, rodR*0.55, 6)
				} else {
					ms.darkCarbon.addCylinder(corners[b][nk], corners[b+1][k], rodR*0.55, rodR*0.55, 6)
				}
			}
		}
	}
}

// mspcbBuildRTGCylinder builds a finned Radioisotope Thermoelectric Generator cylinder along p0 -> p1.
func mspcbBuildRTGCylinder(ms *mspcbMeshSet, p0, p1 mspcbVec3, radius float64, fins int, lit bool) {
	axis := mspcbSub(p1, p0)
	length := mspcbLen(axis)
	if length < 1e-4 || radius <= 1e-4 {
		return
	}
	if fins < 4 {
		fins = 4
	}
	u, v, w := mspcbOrthoBasis(axis)

	// Core pressure vessel cylinder & end collars.
	ms.darkCarbon.addCylinder(p0, p1, radius, radius, 14)
	ms.titanium.addCylinder(p0, mspcbAdd(p0, mspcbScale(w, length*0.10)), radius*1.12, radius*1.08, 14)
	ms.titanium.addCylinder(mspcbSub(p1, mspcbScale(w, length*0.10)), p1, radius*1.08, radius*1.12, 14)

	// Radial cooling fins.
	finLen := length * 0.78
	finDepth := radius * 0.72
	finThick := math.Max(0.010, radius*0.11)
	mid := mspcbAdd(p0, mspcbScale(w, length*0.5))
	for i := 0; i < fins; i++ {
		ang := float64(i) / float64(fins) * 2 * math.Pi
		rad := mspcbAdd(mspcbScale(u, math.Cos(ang)), mspcbScale(v, math.Sin(ang)))
		tan := mspcbUnit(mspcbCross(w, rad))
		fc := mspcbAdd(mid, mspcbScale(rad, radius+finDepth*0.45))
		ms.radiator.addFrameBox(fc, rad, tan, w, finDepth, finThick, finLen)
	}

	// Subtle thermal core indicator band near center when lit.
	if lit {
		band0 := mspcbAdd(p0, mspcbScale(w, length*0.46))
		band1 := mspcbAdd(p0, mspcbScale(w, length*0.54))
		ms.thermalGlow.addCylinder(band0, band1, radius*1.04, radius*1.04, 14)
	}
}

// mspcbBuildRCSQuad builds an attitude-control RCS thruster quad block with 4 flared conical nozzles.
func mspcbBuildRCSQuad(ms *mspcbMeshSet, pos, outDir mspcbVec3, scale float64) {
	u, v, w := mspcbOrthoBasis(outDir)
	ms.titanium.addFrameBox(pos, u, v, w, 0.14*scale, 0.14*scale, 0.12*scale)

	nozzleDirs := []mspcbVec3{
		u,
		mspcbScale(u, -1),
		v,
		mspcbScale(v, -1),
	}
	for _, nd := range nozzleDirs {
		base := mspcbAdd(pos, mspcbScale(nd, 0.065*scale))
		throat := mspcbAdd(base, mspcbScale(nd, 0.035*scale))
		exit := mspcbAdd(throat, mspcbScale(nd, 0.095*scale))
		ms.copperAccent.addCylinder(base, throat, 0.020*scale, 0.014*scale, 8)
		ms.darkCarbon.addCylinder(throat, exit, 0.014*scale, 0.038*scale, 10)
	}
}

// mspcbBuildCameraUnit builds an optical camera/spectrometer barrel with baffled sunshade, coated lens, and optional LED.
func mspcbBuildCameraUnit(ms *mspcbMeshSet, base, aimDir mspcbVec3, radius, length float64, lit bool) {
	u, v, w := mspcbOrthoBasis(aimDir)
	// Rear electronics housing.
	ms.darkCarbon.addFrameBox(
		mspcbAdd(base, mspcbScale(w, length*0.18)),
		u, v, w, radius*2.1, radius*2.1, length*0.36,
	)
	// Main cylindrical optical barrel.
	barrelStart := mspcbAdd(base, mspcbScale(w, length*0.34))
	barrelEnd := mspcbAdd(base, mspcbScale(w, length*0.84))
	ms.titanium.addCylinder(barrelStart, barrelEnd, radius*0.92, radius*0.86, 16)

	// Flared sun-baffle hood.
	baffleEnd := mspcbAdd(base, mspcbScale(w, length))
	ms.darkCarbon.addCylinder(barrelEnd, baffleEnd, radius*0.86, radius*1.08, 16)
	ms.titanium.addTorus(baffleEnd, w, radius*1.08, radius*0.07, 16, 6)

	// Coated optical glass lens recessed inside barrel tip.
	lensPos := mspcbAdd(base, mspcbScale(w, length*0.80))
	ms.opticalGlass.addEllipsoid(lensPos.x, lensPos.y, lensPos.z, radius*0.72, radius*0.72, radius*0.72, 8, 14)

	// Small status/calibration sensor ring.
	ledPos := mspcbAdd(mspcbAdd(base, mspcbScale(w, length*0.38)), mspcbScale(v, radius*1.12))
	if lit {
		ms.sensorGlow.addEllipsoid(ledPos.x, ledPos.y, ledPos.z, radius*0.18, radius*0.18, radius*0.18, 6, 10)
	} else {
		ms.copperAccent.addEllipsoid(ledPos.x, ledPos.y, ledPos.z, radius*0.18, radius*0.18, radius*0.18, 6, 10)
	}
}

// mspcbBuildSolarWing builds a deployable multi-segment solar panel wing extending along dir (+X or -X).
func mspcbBuildSolarWing(ms *mspcbMeshSet, root mspcbVec3, dirX float64, wingLen, wingChord float64, panels int, tiltRad float64) {
	if panels < 1 {
		panels = 1
	}
	dir := mspcbVec3{dirX, 0, 0}
	if dirX >= 0 {
		dir.x = 1
	} else {
		dir.x = -1
	}
	// Panel surface normal tilted around X axis.
	nUp := mspcbUnit(mspcbVec3{0, math.Cos(tiltRad), math.Sin(tiltRad)})
	cAxis := mspcbUnit(mspcbCross(nUp, dir))

	// Rotary solar-array drive actuator (SADA) hub & V-yoke struts.
	yokeLen := math.Min(0.55, wingLen*0.14)
	hubEnd := mspcbAdd(root, mspcbScale(dir, yokeLen*0.32))
	ms.titanium.addCylinder(root, hubEnd, 0.11, 0.09, 12)
	yokeEnd := mspcbAdd(root, mspcbScale(dir, yokeLen))
	for _, s := range []float64{-1, 1} {
		tip := mspcbAdd(yokeEnd, mspcbScale(cAxis, s*wingChord*0.34))
		ms.titanium.addCylinder(hubEnd, tip, 0.026, 0.022, 8)
	}
	ms.titanium.addCylinder(
		mspcbAdd(yokeEnd, mspcbScale(cAxis, -wingChord*0.36)),
		mspcbAdd(yokeEnd, mspcbScale(cAxis, wingChord*0.36)),
		0.024, 0.024, 8,
	)

	// Articulated solar panel segments.
	arrayLen := wingLen - yokeLen
	gap := 0.045
	segLen := (arrayLen - gap*float64(panels-1)) / float64(panels)
	if segLen < 0.25 {
		segLen = 0.25
	}
	frameThick := 0.036
	cellThick := 0.016

	for p := 0; p < panels; p++ {
		segStart := yokeLen + float64(p)*(segLen+gap)
		segCenter := mspcbAdd(root, mspcbScale(dir, segStart+segLen*0.5))

		// Metallic perimeter backing frame.
		ms.titanium.addFrameBox(segCenter, dir, cAxis, nUp, segLen, wingChord, frameThick)

		// Rear structural stiffening ribs.
		rearCenter := mspcbSub(segCenter, mspcbScale(nUp, frameThick*0.65))
		ms.darkCarbon.addFrameBox(rearCenter, dir, cAxis, nUp, segLen*0.94, 0.045, 0.026)

		// Photovoltaic silicon cell grid (2 columns x 3 rows per segment) on front face.
		cols := 2
		rows := 3
		padL := 0.055
		padC := 0.050
		cellL := (segLen - padL*float64(cols+1)) / float64(cols)
		cellC := (wingChord - padC*float64(rows+1)) / float64(rows)
		if cellL > 0.04 && cellC > 0.04 {
			for ci := 0; ci < cols; ci++ {
				offL := -segLen*0.5 + padL + cellL*0.5 + float64(ci)*(cellL+padL)
				for ri := 0; ri < rows; ri++ {
					offC := -wingChord*0.5 + padC + cellC*0.5 + float64(ri)*(cellC+padC)
					cellPos := mspcbAdd(segCenter, mspcbScale(dir, offL))
					cellPos = mspcbAdd(cellPos, mspcbScale(cAxis, offC))
					cellPos = mspcbAdd(cellPos, mspcbScale(nUp, frameThick*0.5+cellThick*0.42))
					ms.solarSilicon.addFrameBox(cellPos, dir, cAxis, nUp, cellL, cellC, cellThick)
				}
			}
			// Silver/copper busbar strip down the center of the segment.
			busPos := mspcbAdd(segCenter, mspcbScale(nUp, frameThick*0.5+cellThick*0.5))
			ms.copperAccent.addFrameBox(busPos, dir, cAxis, nUp, segLen*0.94, 0.022, 0.012)
		}

		// Inter-panel hinge knuckles.
		if p < panels-1 {
			hingeX := segStart + segLen + gap*0.5
			for _, s := range []float64{-0.32, 0.32} {
				hCenter := mspcbAdd(mspcbAdd(root, mspcbScale(dir, hingeX)), mspcbScale(cAxis, s*wingChord))
				ms.copperAccent.addCylinder(
					mspcbSub(hCenter, mspcbScale(cAxis, 0.05)),
					mspcbAdd(hCenter, mspcbScale(cAxis, 0.05)),
					0.026, 0.026, 8,
				)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Style 1: Voyager-Style High-Gain Dish Deep-Space Probe
// ---------------------------------------------------------------------------

func mspcbBuildVoyager(ms *mspcbMeshSet, cfg mspcbConfig, rng *mspcbRNG) {
	dishR := cfg.diameter * 0.5
	dishDepth := math.Max(0.28, dishR*0.30)
	busR := math.Min(dishR*0.52, math.Max(0.55, cfg.diameter*0.26))
	busH := math.Max(0.45, cfg.height*0.20)

	// Vertical layout: propulsion ring at bottom, decagonal bus in middle, HGA dish on top.
	busY0 := 0.55
	busY1 := busY0 + busH
	dishVertexY := busY1 + math.Max(0.28, cfg.height*0.14)

	// 1. Faceted 10-sided MLI gold-foil spacecraft bus.
	ms.goldFoil.addFacetedMLIPrism(0, busY0, busY1, 0, busR, busR, 10, 3, busR*0.018, rng)

	// Upper & lower structural titanium flange rings around decagonal bus.
	ms.titanium.addTorus(mspcbVec3{0, busY0, 0}, mspcbVec3{0, 1, 0}, busR*1.02, 0.032, 20, 6)
	ms.titanium.addTorus(mspcbVec3{0, busY1, 0}, mspcbVec3{0, 1, 0}, busR*1.02, 0.032, 20, 6)

	// 10 corner longeron posts, electronics bay frames, and thermal louver slats.
	for i := 0; i < 10; i++ {
		ang := float64(i) * 2 * math.Pi / 10.0
		nextAng := float64(i+1) * 2 * math.Pi / 10.0
		midAng := 0.5 * (ang + nextAng)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ms.titanium.addCylinder(
			mspcbVec3{busR * 1.01 * ca, busY0 - 0.02, busR * 1.01 * sa},
			mspcbVec3{busR * 1.01 * ca, busY1 + 0.02, busR * 1.01 * sa},
			0.024, 0.024, 8,
		)

		// Bay thermal louver shutters on alternating bays.
		out := mspcbVec3{math.Cos(midAng), 0, math.Sin(midAng)}
		tan := mspcbVec3{-math.Sin(midAng), 0, math.Cos(midAng)}
		bayPos := mspcbAdd(mspcbVec3{0, 0.5 * (busY0 + busY1), 0}, mspcbScale(out, busR*0.97))
		if i == 1 {
			// Iconic Golden Record plaque mounted on bay 1.
			recPos := mspcbAdd(bayPos, mspcbScale(out, 0.04))
			ms.copperAccent.addCylinder(
				mspcbSub(recPos, mspcbScale(out, 0.015)),
				mspcbAdd(recPos, mspcbScale(out, 0.015)),
				busH*0.32, busH*0.32, 20,
			)
			ms.goldFoil.addTorus(mspcbAdd(recPos, mspcbScale(out, 0.012)), out, busH*0.22, 0.012, 16, 6)
		} else if i%2 == 0 {
			for sl := -2; sl <= 2; sl++ {
				slatY := 0.5*(busY0+busY1) + float64(sl)*(busH*0.14)
				slatPos := mspcbAdd(mspcbVec3{0, slatY, 0}, mspcbScale(out, busR*0.99))
				ms.radiator.addFrameBox(slatPos, tan, mspcbVec3{0, 1, 0}, out, busR*0.42, busH*0.07, 0.03)
			}
		} else {
			// Dark recessed electronics module panel.
			ms.darkCarbon.addFrameBox(bayPos, tan, mspcbVec3{0, 1, 0}, out, busR*0.44, busH*0.62, 0.04)
		}
	}

	// Lower monopropellant hydrazine tank dome & adapter ring.
	ms.titanium.addCylinder(mspcbVec3{0, busY0 - 0.36, 0}, mspcbVec3{0, busY0, 0}, busR*0.58, busR*0.76, 16)
	ms.darkCarbon.addEllipsoid(0, busY0-0.36, 0, busR*0.44, 0.24, busR*0.44, 10, 16)
	// Aft attitude/trajectory correction thruster nozzle.
	ms.copperAccent.addCylinder(mspcbVec3{0, busY0 - 0.55, 0}, mspcbVec3{0, busY0 - 0.35, 0}, 0.14, 0.06, 14)

	// 2. Parabolic High-Gain Dish Antenna atop 6 hexapod mounting struts.
	mspcbBuildHighGainDish(ms, mspcbVec3{0, dishVertexY, 0}, mspcbVec3{0, 1, 0}, dishR, dishDepth, cfg.lit)
	for i := 0; i < 6; i++ {
		a0 := float64(i) * 2 * math.Pi / 6.0
		a1 := a0 + math.Pi/6.0
		pBot := mspcbVec3{busR * 0.88 * math.Cos(a0), busY1, busR * 0.88 * math.Sin(a0)}
		pTop := mspcbVec3{dishR * 0.42 * math.Cos(a1), dishVertexY + dishDepth*0.16, dishR * 0.42 * math.Sin(a1)}
		ms.titanium.addCylinder(pBot, pTop, 0.026, 0.022, 8)
	}

	// 3. Deployable Magnetometer Truss Boom extending along +X.
	magLen := math.Max(2.20, cfg.span*0.54)
	magStart := mspcbVec3{busR * 0.92, busY0 + busH*0.52, 0}
	magEnd := mspcbVec3{busR*0.92 + magLen, busY0 + busH*0.42, 0}
	mspcbBuildTrussBoom(ms, magStart, magEnd, 0.12, 10)

	// Mid-boom & tip magnetometer sensor canisters.
	magMid := mspcbAdd(magStart, mspcbScale(mspcbSub(magEnd, magStart), 0.56))
	ms.goldFoil.addCylinder(
		mspcbSub(magMid, mspcbVec3{0.08, 0, 0}),
		mspcbAdd(magMid, mspcbVec3{0.08, 0, 0}),
		0.09, 0.09, 10,
	)
	ms.copperAccent.addCylinder(
		magEnd,
		mspcbAdd(magEnd, mspcbVec3{0.24, 0, 0}),
		0.085, 0.065, 12,
	)
	if cfg.lit {
		tipBeacon := mspcbAdd(magEnd, mspcbVec3{0.26, 0, 0})
		ms.beaconGlow.addEllipsoid(tipBeacon.x, tipBeacon.y, tipBeacon.z, 0.04, 0.04, 0.04, 8, 12)
	}

	// 4. RTG Power Boom with 3 finned RTG cylinders extending toward -X / -Z.
	rtgLen := math.Max(1.60, cfg.span*0.30)
	rtgDir := mspcbUnit(mspcbVec3{-0.88, -0.14, -0.45})
	rtgStart := mspcbAdd(mspcbVec3{0, busY0 + busH*0.38, 0}, mspcbScale(rtgDir, busR*0.86))
	rtgEnd := mspcbAdd(rtgStart, mspcbScale(rtgDir, rtgLen))
	mspcbBuildTrussBoom(ms, rtgStart, mspcbAdd(rtgStart, mspcbScale(rtgDir, rtgLen*0.34)), 0.11, 3)

	// 3 stacked finned RTG cylinders along the outer 66% of the RTG boom.
	seg0 := mspcbAdd(rtgStart, mspcbScale(rtgDir, rtgLen*0.34))
	segLen := (rtgLen * 0.66) / 3.0
	for k := 0; k < 3; k++ {
		c0 := mspcbAdd(seg0, mspcbScale(rtgDir, float64(k)*segLen+0.02))
		c1 := mspcbAdd(seg0, mspcbScale(rtgDir, float64(k+1)*segLen-0.02))
		mspcbBuildRTGCylinder(ms, c0, c1, 0.13, 8, cfg.lit)
	}
	ms.titanium.addCylinder(mspcbSub(rtgEnd, mspcbScale(rtgDir, 0.04)), mspcbAdd(rtgEnd, mspcbScale(rtgDir, 0.08)), 0.11, 0.05, 10)

	// 5. Science Scan Platform Boom extending toward -X / +Z with optical cameras & spectrometers.
	sciLen := math.Max(1.30, cfg.span*0.24)
	sciDir := mspcbUnit(mspcbVec3{-0.76, -0.05, 0.65})
	sciStart := mspcbAdd(mspcbVec3{0, busY0 + busH*0.58, 0}, mspcbScale(sciDir, busR*0.88))
	sciEnd := mspcbAdd(sciStart, mspcbScale(sciDir, sciLen))
	mspcbBuildTrussBoom(ms, sciStart, sciEnd, 0.095, 5)

	// Articulated gimbal head & optical camera suite.
	ms.titanium.addCylinder(
		mspcbSub(sciEnd, mspcbVec3{0, 0.14, 0}),
		mspcbAdd(sciEnd, mspcbVec3{0, 0.14, 0}),
		0.09, 0.09, 12,
	)
	platCenter := mspcbAdd(sciEnd, mspcbVec3{0, 0.18, 0})
	ms.goldFoil.addBox(platCenter.x, platCenter.y, platCenter.z, 0.42, 0.24, 0.34)

	camYaw := rng.rangeF(-0.25, 0.25)
	camAim := mspcbUnit(mspcbVec3{-0.35 + camYaw, 0.08, 0.92})
	mspcbBuildCameraUnit(ms, mspcbAdd(platCenter, mspcbVec3{-0.10, 0.02, 0.12}), camAim, 0.085, 0.36, cfg.lit)
	mspcbBuildCameraUnit(ms, mspcbAdd(platCenter, mspcbVec3{0.12, -0.02, 0.12}), camAim, 0.055, 0.26, cfg.lit)
	// IRIS infrared spectrometer cylinder beside cameras.
	irisBase := mspcbAdd(platCenter, mspcbVec3{0.02, 0.14, 0.04})
	ms.radiator.addCylinder(irisBase, mspcbAdd(irisBase, mspcbScale(camAim, 0.28)), 0.11, 0.13, 14)

	// Twin V-shaped plasma wave dipole whip antennas.
	for _, s := range []float64{-1, 1} {
		whipDir := mspcbUnit(mspcbVec3{0.18, -0.48, s * 0.86})
		wStart := mspcbVec3{0.22, busY0 + 0.10, s * busR * 0.72}
		wEnd := mspcbAdd(wStart, mspcbScale(whipDir, math.Max(1.6, cfg.span*0.28)))
		ms.copperAccent.addCylinder(wStart, wEnd, 0.014, 0.005, 6)
	}

	// 6. Four attitude RCS thruster quads on outrigger brackets around bus.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		out := mspcbVec3{math.Cos(ang), 0, math.Sin(ang)}
		pIn := mspcbAdd(mspcbVec3{0, busY0 + busH*0.22, 0}, mspcbScale(out, busR*0.95))
		pOut := mspcbAdd(pIn, mspcbScale(out, 0.24))
		ms.titanium.addCylinder(pIn, pOut, 0.022, 0.018, 8)
		mspcbBuildRCSQuad(ms, pOut, out, 0.92)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Gold-Foil Planetary Orbiter Satellite with Solar Wings
// ---------------------------------------------------------------------------

func mspcbBuildOrbiter(ms *mspcbMeshSet, cfg mspcbConfig, rng *mspcbRNG) {
	busR := math.Max(0.52, cfg.diameter*0.38)
	busH := math.Max(1.10, cfg.height*0.54)
	busY0 := 0.75
	busY1 := busY0 + busH

	// 1. Tall octagonal MLI gold-foil orbiter bus with structural corner rails.
	ms.goldFoil.addFacetedMLIPrism(0, busY0, busY1, 0, busR, busR*0.94, 8, 4, busR*0.020, rng)

	// Top, mid, and bottom titanium deck rings.
	for _, y := range []float64{busY0, busY0 + busH*0.50, busY1} {
		ms.titanium.addTorus(mspcbVec3{0, y, 0}, mspcbVec3{0, 1, 0}, busR*0.99, 0.032, 20, 6)
	}
	for i := 0; i < 8; i++ {
		ang := float64(i) * 2 * math.Pi / 8.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		ms.titanium.addCylinder(
			mspcbVec3{busR * 0.98 * ca, busY0, busR * 0.98 * sa},
			mspcbVec3{busR * 0.93 * ca, busY1, busR * 0.93 * sa},
			0.026, 0.024, 8,
		)
	}

	// Side thermal radiator panels on +Z and -Z faces.
	for _, sz := range []float64{-1, 1} {
		ms.radiator.addBox(0, busY0+busH*0.52, sz*busR*0.95, busR*0.62, busH*0.44, 0.045)
		// Louver ribs across radiator.
		for k := -2; k <= 2; k++ {
			ms.titanium.addBox(0, busY0+busH*0.52+float64(k)*busH*0.08, sz*(busR*0.975), busR*0.60, 0.018, 0.024)
		}
	}

	// Lower launch-adapter ring & main orbital-insertion bi-propellant engine bell.
	ms.titanium.addCylinder(mspcbVec3{0, busY0 - 0.18, 0}, mspcbVec3{0, busY0, 0}, busR*0.66, busR*0.78, 20)
	ms.darkCarbon.addCylinder(mspcbVec3{0, busY0 - 0.72, 0}, mspcbVec3{0, busY0 - 0.18, 0}, busR*0.36, busR*0.16, 20)
	ms.copperAccent.addTorus(mspcbVec3{0, busY0 - 0.72, 0}, mspcbVec3{0, 1, 0}, busR*0.36, 0.022, 20, 6)
	ms.copperAccent.addTorus(mspcbVec3{0, busY0 - 0.46, 0}, mspcbVec3{0, 1, 0}, busR*0.26, 0.016, 20, 6)
	if cfg.lit {
		ms.thermalGlow.addEllipsoid(0, busY0-0.56, 0, busR*0.20, 0.09, busR*0.20, 8, 14)
	}

	// 2. Gimbaled High-Gain Parabolic Dish Antenna mounted on top deck.
	dishR := math.Max(0.55, cfg.diameter*0.48)
	dishDepth := dishR * 0.28
	gimbalBase := mspcbVec3{0, busY1, 0}
	gimbalTop := mspcbVec3{0, busY1 + 0.34, 0}
	ms.titanium.addCylinder(gimbalBase, gimbalTop, 0.12, 0.09, 14)
	// Yoke fork.
	ms.titanium.addBox(0, busY1+0.34, 0, 0.34, 0.06, 0.12)
	dishTilt := 0.38 + rng.rangeF(-0.08, 0.08)
	dishAxis := mspcbUnit(mspcbVec3{0, math.Cos(dishTilt), math.Sin(dishTilt)})
	dishVertex := mspcbAdd(gimbalTop, mspcbScale(dishAxis, 0.12))
	mspcbBuildHighGainDish(ms, dishVertex, dishAxis, dishR, dishDepth, cfg.lit)

	// 3. Twin Deployable Solar Panel Wings extending along -X and +X.
	wingLen := math.Max(1.80, (cfg.span-busR*2.0)*0.5)
	wingChord := math.Max(0.72, busH*0.58)
	wingY := busY0 + busH*0.56
	wingTilt := 0.28 + rng.rangeF(-0.10, 0.10)
	mspcbBuildSolarWing(ms, mspcbVec3{busR * 0.94, wingY, 0}, 1, wingLen, wingChord, 3, wingTilt)
	mspcbBuildSolarWing(ms, mspcbVec3{-busR * 0.94, wingY, 0}, -1, wingLen, wingChord, 3, wingTilt)

	// 4. Planetary Mapping Optical Camera Deck, Star Trackers & Radar Altimeter.
	// High-resolution mapping telescope on +Z deck corner.
	camBase := mspcbVec3{busR * 0.32, busY0 + busH*0.24, busR * 0.78}
	mspcbBuildCameraUnit(ms, camBase, mspcbVec3{0.12, -0.35, 0.92}, 0.12, 0.44, cfg.lit)
	// Secondary multi-spectral camera on -X/+Z side.
	mspcbBuildCameraUnit(ms, mspcbVec3{-busR * 0.34, busY0 + busH*0.26, busR * 0.76}, mspcbVec3{-0.10, -0.25, 0.96}, 0.08, 0.30, cfg.lit)

	// Twin star-tracker optical baffles on top deck edges.
	for _, sx := range []float64{-1, 1} {
		stBase := mspcbVec3{sx * busR * 0.56, busY1 + 0.02, -busR * 0.42}
		stDir := mspcbUnit(mspcbVec3{sx * 0.45, 0.78, -0.42})
		ms.darkCarbon.addCylinder(stBase, mspcbAdd(stBase, mspcbScale(stDir, 0.28)), 0.055, 0.095, 12)
		lensP := mspcbAdd(stBase, mspcbScale(stDir, 0.14))
		ms.opticalGlass.addEllipsoid(lensP.x, lensP.y, lensP.z, 0.05, 0.05, 0.05, 6, 10)
	}

	// Magnetometer stub boom extending aft (-Z).
	magStart := mspcbVec3{0, busY0 + busH*0.76, -busR * 0.92}
	magEnd := mspcbVec3{0, busY0 + busH*0.86, -busR*0.92 - math.Max(1.0, cfg.diameter*0.65)}
	mspcbBuildTrussBoom(ms, magStart, magEnd, 0.075, 5)
	ms.copperAccent.addCylinder(magEnd, mspcbAdd(magEnd, mspcbVec3{0, 0, -0.18}), 0.065, 0.05, 10)

	// S-band omni antenna mast & telemetry beacon on top deck.
	omniBase := mspcbVec3{-busR * 0.52, busY1, busR * 0.48}
	omniTop := mspcbVec3{-busR * 0.52, busY1 + 0.58, busR * 0.48}
	ms.titanium.addCylinder(omniBase, omniTop, 0.020, 0.015, 8)
	ms.copperAccent.addCylinder(mspcbSub(omniTop, mspcbVec3{0, 0.12, 0}), omniTop, 0.042, 0.036, 10)
	if cfg.lit {
		ms.beaconGlow.addEllipsoid(omniTop.x, omniTop.y+0.03, omniTop.z, 0.038, 0.038, 0.038, 8, 12)
	}

	// 5. Four corner attitude RCS thruster quads.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		out := mspcbVec3{math.Cos(ang), 0, math.Sin(ang)}
		pIn := mspcbAdd(mspcbVec3{0, busY0 + 0.18, 0}, mspcbScale(out, busR*0.95))
		pOut := mspcbAdd(pIn, mspcbScale(out, 0.18))
		ms.titanium.addCylinder(pIn, pOut, 0.022, 0.018, 8)
		mspcbBuildRCSQuad(ms, pOut, out, 0.88)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Sci-Fi Autonomous Spherical Recon Drone Probe
// ---------------------------------------------------------------------------

func mspcbBuildRecon(ms *mspcbMeshSet, cfg mspcbConfig, rng *mspcbRNG) {
	hullR := cfg.diameter * 0.5
	centerY := math.Max(hullR+0.55, cfg.height*0.48)
	center := mspcbVec3{0, centerY, 0}

	// 1. Armored Segmented Spherical Hull with Equatorial Mechanical Trench.
	// Inner dark core sphere visible through equatorial trench.
	ms.darkCarbon.addEllipsoid(center.x, center.y, center.z, hullR*0.92, hullR*0.92, hullR*0.92, 14, 24)

	// Upper & lower armored hemisphere shells (slightly flattened polar armor plates).
	ms.dishCeramic.addEllipsoid(center.x, center.y+hullR*0.10, center.z, hullR*0.98, hullR*0.88, hullR*0.98, 12, 24)
	ms.dishCeramic.addEllipsoid(center.x, center.y-hullR*0.10, center.z, hullR*0.96, hullR*0.86, hullR*0.96, 12, 24)

	// Equatorial dark-carbon recessed ring & gold MLI thermal accent band.
	ms.darkCarbon.addTorus(center, mspcbVec3{0, 1, 0}, hullR*0.95, hullR*0.09, 28, 8)
	ms.titanium.addTorus(mspcbVec3{0, centerY + hullR*0.14, 0}, mspcbVec3{0, 1, 0}, hullR*0.97, hullR*0.032, 28, 6)
	ms.titanium.addTorus(mspcbVec3{0, centerY - hullR*0.14, 0}, mspcbVec3{0, 1, 0}, hullR*0.97, hullR*0.032, 28, 6)

	// Gold MLI foil thermal armor panels mounted on upper/lower quadrants.
	for i := 0; i < 6; i++ {
		ang := float64(i)*2*math.Pi/6.0 + math.Pi/6.0
		// Skip directly in front (+Z) where primary optical eye sits.
		if math.Sin(ang) > 0.72 {
			continue
		}
		rad := mspcbVec3{math.Cos(ang), 0, math.Sin(ang)}
		tan := mspcbVec3{-math.Sin(ang), 0, math.Cos(ang)}
		panelPos := mspcbAdd(center, mspcbScale(rad, hullR*0.93))
		panelPos.y += hullR * (0.34 + rng.rangeF(-0.03, 0.03))
		upDir := mspcbUnit(mspcbSub(panelPos, center))
		panelTan := mspcbUnit(mspcbCross(upDir, tan))
		ms.goldFoil.addFrameBox(panelPos, tan, panelTan, upDir, hullR*0.42, hullR*0.28, hullR*0.05)
	}

	// Dorsal & ventral armored polar collar caps.
	ms.titanium.addCylinder(
		mspcbVec3{0, centerY + hullR*0.88, 0},
		mspcbVec3{0, centerY + hullR*1.02, 0},
		hullR*0.42, hullR*0.32, 16,
	)
	ms.titanium.addCylinder(
		mspcbVec3{0, centerY - hullR*1.00, 0},
		mspcbVec3{0, centerY - hullR*0.86, 0},
		hullR*0.30, hullR*0.40, 16,
	)

	// 2. Primary Forward Optical Reconnaissance Eye (+Z) with Glowing Scanner Core.
	eyeBase := mspcbVec3{0, centerY, hullR * 0.78}
	eyeTip := mspcbVec3{0, centerY, hullR * 1.12}
	ms.titanium.addCylinder(eyeBase, mspcbVec3{0, centerY, hullR * 1.02}, hullR*0.38, hullR*0.34, 20)
	ms.darkCarbon.addCylinder(mspcbVec3{0, centerY, hullR * 1.00}, eyeTip, hullR*0.30, hullR*0.26, 20)
	ms.titanium.addTorus(eyeTip, mspcbVec3{0, 0, 1}, hullR*0.27, hullR*0.028, 20, 8)
	// Multi-element glass dome lens.
	ms.opticalGlass.addEllipsoid(0, centerY, hullR*1.04, hullR*0.22, hullR*0.22, hullR*0.14, 10, 18)
	if cfg.lit {
		ms.sensorGlow.addTorus(mspcbVec3{0, centerY, hullR * 1.07}, mspcbVec3{0, 0, 1}, hullR*0.16, hullR*0.022, 20, 8)
		ms.sensorGlow.addEllipsoid(0, centerY, hullR*1.06, hullR*0.065, hullR*0.065, hullR*0.055, 8, 12)
	} else {
		ms.copperAccent.addTorus(mspcbVec3{0, centerY, hullR * 1.07}, mspcbVec3{0, 0, 1}, hullR*0.16, hullR*0.022, 20, 8)
	}

	// Flanking secondary micro-sensor cameras left & right of primary eye.
	for _, sx := range []float64{-1, 1} {
		secBase := mspcbVec3{sx * hullR * 0.44, centerY + hullR*0.04, hullR * 0.74}
		mspcbBuildCameraUnit(ms, secBase, mspcbVec3{sx * 0.24, 0, 0.97}, hullR*0.095, hullR*0.32, cfg.lit)
	}

	// 3. Compact Dorsal High-Gain Parabolic Relay Dish + Twin Whip Antennas.
	dishR := math.Max(0.36, hullR*0.58)
	dishDepth := dishR * 0.30
	mastBase := mspcbVec3{0, centerY + hullR*1.00, -hullR * 0.06}
	mastTop := mspcbVec3{0, centerY + hullR*1.26, -hullR * 0.06}
	ms.titanium.addCylinder(mastBase, mastTop, hullR*0.10, hullR*0.08, 12)
	dishAxis := mspcbUnit(mspcbVec3{0, 0.88, -0.47})
	mspcbBuildHighGainDish(ms, mspcbAdd(mastTop, mspcbScale(dishAxis, 0.05)), dishAxis, dishR, dishDepth, cfg.lit)

	for _, sx := range []float64{-1, 1} {
		wBase := mspcbVec3{sx * hullR * 0.28, centerY + hullR*0.92, -hullR * 0.20}
		wTop := mspcbVec3{sx * hullR * 0.56, centerY + hullR*1.68, -hullR * 0.38}
		ms.copperAccent.addCylinder(wBase, wTop, 0.015, 0.006, 8)
		if cfg.lit {
			ms.beaconGlow.addEllipsoid(wTop.x, wTop.y, wTop.z, 0.028, 0.028, 0.028, 6, 10)
		}
	}

	// 4. Deployable Radial Stabilizer / Solar-Collector Sensor Vanes.
	vaneSpan := math.Max(0.55, (cfg.span-cfg.diameter)*0.52)
	for _, sx := range []float64{-1, 1} {
		// Upper & lower swept solar-collector vanes on each flank.
		for _, sy := range []float64{-1, 1} {
			vDir := mspcbUnit(mspcbVec3{sx * 0.92, sy * 0.36, -0.14})
			vStart := mspcbAdd(center, mspcbScale(vDir, hullR*0.92))
			vEnd := mspcbAdd(vStart, mspcbScale(vDir, vaneSpan))
			vMid := mspcbScale(mspcbAdd(vStart, vEnd), 0.5)
			vNorm := mspcbUnit(mspcbCross(vDir, mspcbVec3{0, 0, 1}))
			vChordDir := mspcbUnit(mspcbCross(vNorm, vDir))

			// Structural hinge strut & armored fin frame.
			ms.titanium.addCylinder(vStart, mspcbAdd(vStart, mspcbScale(vDir, vaneSpan*0.22)), 0.042, 0.036, 8)
			ms.titanium.addFrameBox(vMid, vDir, vChordDir, vNorm, vaneSpan*0.86, hullR*0.36, 0.032)
			// Photovoltaic silicon strip inlaid on both sides of vane.
			ms.solarSilicon.addFrameBox(vMid, vDir, vChordDir, vNorm, vaneSpan*0.72, hullR*0.24, 0.040)
			// Tip magnetometer/sensor needle.
			ms.copperAccent.addCylinder(vEnd, mspcbAdd(vEnd, mspcbScale(vDir, 0.16)), 0.018, 0.006, 8)
		}
	}

	// 5. Ventral Articulated Sampling / Magnetometer Probe & 3 Landing/Docking Prongs.
	probeTop := mspcbVec3{0, centerY - hullR*0.98, 0}
	probeTip := mspcbVec3{0, centerY - hullR*1.58, 0}
	ms.titanium.addCylinder(probeTop, mspcbVec3{0, centerY - hullR*1.28, 0}, hullR*0.14, hullR*0.09, 12)
	ms.copperAccent.addCylinder(mspcbVec3{0, centerY - hullR*1.28, 0}, probeTip, hullR*0.07, hullR*0.03, 10)
	if cfg.lit {
		ms.beaconGlow.addEllipsoid(probeTip.x, probeTip.y, probeTip.z, 0.036, 0.036, 0.036, 8, 12)
	}
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + math.Pi/6.0
		pTop := mspcbVec3{hullR * 0.44 * math.Cos(ang), centerY - hullR*0.84, hullR * 0.44 * math.Sin(ang)}
		pKnee := mspcbVec3{hullR * 0.72 * math.Cos(ang), centerY - hullR*1.16, hullR * 0.72 * math.Sin(ang)}
		pFoot := mspcbVec3{hullR * 0.58 * math.Cos(ang), centerY - hullR*1.52, hullR * 0.58 * math.Sin(ang)}
		ms.titanium.addCylinder(pTop, pKnee, 0.032, 0.026, 8)
		ms.darkCarbon.addCylinder(pKnee, pFoot, 0.026, 0.020, 8)
		ms.titanium.addCylinder(pFoot, mspcbSub(pFoot, mspcbVec3{0, 0.04, 0}), 0.055, 0.065, 10)
	}

	// 6. Aft Ion-Propulsion Thruster Ring (-Z) & 4 Attitude RCS Quads.
	ionBase := mspcbVec3{0, centerY, -hullR * 0.84}
	ionExit := mspcbVec3{0, centerY, -hullR * 1.12}
	ms.darkCarbon.addCylinder(ionBase, ionExit, hullR*0.36, hullR*0.28, 18)
	ms.titanium.addTorus(ionExit, mspcbVec3{0, 0, -1}, hullR*0.28, hullR*0.032, 18, 8)
	if cfg.lit {
		ms.thermalGlow.addEllipsoid(0, centerY, -hullR*1.04, hullR*0.20, hullR*0.20, hullR*0.08, 8, 14)
	}

	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		out := mspcbVec3{math.Cos(ang), 0, math.Sin(ang)}
		pPos := mspcbAdd(center, mspcbScale(out, hullR*0.98))
		mspcbBuildRCSQuad(ms, pPos, out, 0.76)
	}
}

func mspcbCleanVec3(v [3]float64) [3]float64 {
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

func mspcbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mspcb-*.tmp")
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

func mspcbWriteGLB(outPath string, opts mspcbOptions) (mspcbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mspcbReport{}, errors.New("gen mesh spaceprobe: output path is required")
	}

	built, rep, err := mspcbBuild(opts)
	if err != nil {
		return mspcbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mspcbReport{}, fmt.Errorf("gen mesh spaceprobe: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mspcbReport{}, fmt.Errorf("gen mesh spaceprobe: mkdir: %w", err)
	}
	if err := mspcbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mspcbReport{}, fmt.Errorf("gen mesh spaceprobe: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
