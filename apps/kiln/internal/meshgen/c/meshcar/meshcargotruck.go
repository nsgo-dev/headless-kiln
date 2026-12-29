package meshcar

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

var MeshcargotruckCommand = &clikit.Command{
	Name:    "meshcargotruck",
	Summary: "Generate procedural military 6x6 canvas-canopy trucks, commercial box-van delivery trucks, and sci-fi armored logistics haulers as GLBs (military, boxvan, scifi)",
	Define:  mcrgtDefine,
}

const (
	mcrgtDefaultStyle = "military"
	mcrgtDefaultLit   = true
	mcrgtDefaultOpen  = false
	mcrgtDefaultSeed  = int64(1)
)

type mcrgtOptions struct {
	Style    string
	Length   float64
	Width    float64
	Height   float64
	Axles    int
	Open     bool
	Lit      bool
	Material string
	Seed     int64
}

type mcrgtReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Axles       int        `json:"axles"`
	Wheels      int        `json:"wheels"`
	Open        bool       `json:"open"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mcrgtResult struct {
	clikit.Result
	mcrgtReport
}

func mcrgtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		width    float64
		height   float64
		axles    int
		openDoor bool
		lit      bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcrgtDefaultStyle, "truck `style`: military, boxvan, or scifi; kiln gen mesh boxtruck is the full version of boxvan")
	fs.Float64Var(&length, "length", 0, "overall truck `length` along Z in meters (0 uses style default)")
	fs.Float64Var(&width, "width", 0, "overall truck `width` along X in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall truck `height` along Y in meters (0 uses style default)")
	fs.IntVar(&axles, "axles", 0, "number of `axles`: 2 (4-wheel) or 3 (6-wheel); 0 uses style default")
	clikit.OpenSwitchVar(fs, &openDoor, "open", mcrgtDefaultOpen, "open `fraction`, 0 or 1: open hinged tailgate, rear cargo doors, or armored loading ramp")
	fs.BoolVar(&lit, "lit", mcrgtDefaultLit, "enable emissive headlights, clearance markers, and taillights")
	fs.StringVar(&material, "material", "", "material `preset`: olive, desert, arctic, white, express, titanium, or hazard (empty uses style default)")
	fs.Int64Var(&seed, "seed", mcrgtDefaultSeed, "deterministic PRNG `seed` for canopy, tread, and cargo variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cargotruck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cargotruck needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mcrgtValidStyle(style) {
			return clikit.Usagef("-style must be military, boxvan, or scifi, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material != "" && !mcrgtValidMaterial(material) {
			return clikit.Usagef("-material must be olive, desert, arctic, white, express, titanium, or hazard, got %q", material)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["length"] && (math.IsNaN(length) || math.IsInf(length, 0) || length <= 0) {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if visited["axles"] && axles != 2 && axles != 3 {
			return clikit.Usagef("-axles must be 2 or 3, got %d", axles)
		}

		opts := mcrgtOptions{
			Style:    style,
			Length:   length,
			Width:    width,
			Height:   height,
			Axles:    axles,
			Open:     openDoor,
			Lit:      lit,
			Material: material,
			Seed:     seed,
		}

		rep, err := mcrgtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrgtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcargotruck"},
			mcrgtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2fm, wheels=%d, open=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Height, rep.Length, rep.Wheels, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcrgtValidStyle(s string) bool {
	switch s {
	case "military", "boxvan", "scifi":
		return true
	default:
		return false
	}
}

func mcrgtValidMaterial(m string) bool {
	switch m {
	case "olive", "desert", "arctic", "white", "express", "titanium", "hazard":
		return true
	default:
		return false
	}
}

func mcrgtStyleDefaults(style string) (length, width, height float64, axles int, material string) {
	switch style {
	case "boxvan":
		return 7.20, 2.45, 3.35, 2, "white"
	case "scifi":
		return 8.40, 2.90, 3.45, 3, "titanium"
	default:
		return 7.60, 2.50, 3.20, 3, "olive"
	}
}

type mcrgtConfig struct {
	style    string
	material string
	length   float64
	width    float64
	height   float64
	axles    int
	open     bool
	lit      bool
	seed     int64
}

func mcrgtResolveConfig(opts mcrgtOptions) (mcrgtConfig, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mcrgtDefaultStyle
	}
	if !mcrgtValidStyle(style) {
		return mcrgtConfig{}, fmt.Errorf("gen mesh cargotruck: unknown style %q", style)
	}

	defL, defW, defH, defAxles, defMat := mcrgtStyleDefaults(style)

	length := opts.Length
	if length == 0 {
		length = defL
	}
	if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
		return mcrgtConfig{}, fmt.Errorf("gen mesh cargotruck: invalid length %v", length)
	}

	width := opts.Width
	if width == 0 {
		width = defW
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
		return mcrgtConfig{}, fmt.Errorf("gen mesh cargotruck: invalid width %v", width)
	}

	height := opts.Height
	if height == 0 {
		height = defH
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
		return mcrgtConfig{}, fmt.Errorf("gen mesh cargotruck: invalid height %v", height)
	}

	axles := opts.Axles
	if axles == 0 {
		axles = defAxles
	}
	if axles != 2 && axles != 3 {
		return mcrgtConfig{}, fmt.Errorf("gen mesh cargotruck: invalid axles %d (must be 2 or 3)", axles)
	}

	mat := strings.ToLower(strings.TrimSpace(opts.Material))
	if mat == "" {
		mat = defMat
	}
	if !mcrgtValidMaterial(mat) {
		return mcrgtConfig{}, fmt.Errorf("gen mesh cargotruck: unknown material preset %q", mat)
	}

	return mcrgtConfig{
		style:    style,
		material: mat,
		length:   length,
		width:    width,
		height:   height,
		axles:    axles,
		open:     opts.Open,
		lit:      opts.Lit,
		seed:     opts.Seed,
	}, nil
}

// mcrgtRNG is a deterministic SplitMix64 PRNG.
type mcrgtRNG struct {
	state uint64
}

func mcrgtNewRNG(seed int64) *mcrgtRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mcrgtRNG{state: s}
}

func (r *mcrgtRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrgtRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mcrgtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mcrgtVec3 struct {
	x, y, z float64
}

func mcrgtAdd(a, b mcrgtVec3) mcrgtVec3           { return mcrgtVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mcrgtSub(a, b mcrgtVec3) mcrgtVec3           { return mcrgtVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mcrgtScale(a mcrgtVec3, s float64) mcrgtVec3 { return mcrgtVec3{a.x * s, a.y * s, a.z * s} }

func mcrgtCross(a, b mcrgtVec3) mcrgtVec3 {
	return mcrgtVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcrgtNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mcrgtUnit(a mcrgtVec3) mcrgtVec3 {
	nx, ny, nz := mcrgtNormalize3(a.x, a.y, a.z)
	return mcrgtVec3{nx, ny, nz}
}

func mcrgtLen(a mcrgtVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mcrgtOrthoBasis(axis mcrgtVec3) (mcrgtVec3, mcrgtVec3, mcrgtVec3) {
	w := mcrgtUnit(axis)
	ref := mcrgtVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mcrgtVec3{1, 0, 0}
	}
	u := mcrgtUnit(mcrgtCross(ref, w))
	v := mcrgtUnit(mcrgtCross(w, u))
	return u, v, w
}

// mcrgtRotX rotates point p around a horizontal X-axis passing through pivot by angle rad.
func mcrgtRotX(p, pivot mcrgtVec3, rad float64) mcrgtVec3 {
	dy := p.y - pivot.y
	dz := p.z - pivot.z
	c := math.Cos(rad)
	s := math.Sin(rad)
	return mcrgtVec3{
		x: p.x,
		y: pivot.y + dy*c - dz*s,
		z: pivot.z + dy*s + dz*c,
	}
}

// mcrgtRotY rotates point p around a vertical Y-axis passing through pivot by angle rad.
func mcrgtRotY(p, pivot mcrgtVec3, rad float64) mcrgtVec3 {
	dx := p.x - pivot.x
	dz := p.z - pivot.z
	c := math.Cos(rad)
	s := math.Sin(rad)
	return mcrgtVec3{
		x: pivot.x + dx*c + dz*s,
		y: p.y,
		z: pivot.z - dx*s + dz*c,
	}
}

// mcrgtSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mcrgtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcrgtSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcrgtNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcrgtSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcrgtSubmesh) addQuad(a, b, c, d, n mcrgtVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mcrgtSubmesh) addTriFlat(a, b, c mcrgtVec3, ua, va, ub, vb, uc, vc float64) {
	n := mcrgtCross(mcrgtSub(b, a), mcrgtSub(c, a))
	if mcrgtLen(n) < 1e-12 {
		return
	}
	nu := mcrgtUnit(n)
	ia := m.addVertex(a.x, a.y, a.z, nu.x, nu.y, nu.z, ua, va)
	ib := m.addVertex(b.x, b.y, b.z, nu.x, nu.y, nu.z, ub, vb)
	ic := m.addVertex(c.x, c.y, c.z, nu.x, nu.y, nu.z, uc, vc)
	m.addTri(ia, ib, ic)
}

func (m *mcrgtSubmesh) addQuadFlat(a, b, c, d mcrgtVec3, u0, v0, u1, v1 float64) {
	n1 := mcrgtCross(mcrgtSub(b, a), mcrgtSub(c, a))
	n2 := mcrgtCross(mcrgtSub(c, a), mcrgtSub(d, a))
	l1 := mcrgtLen(n1)
	l2 := mcrgtLen(n2)
	if l1 < 1e-12 && l2 < 1e-12 {
		return
	}
	if l1 >= 1e-12 && l2 >= 1e-12 {
		nu := mcrgtUnit(mcrgtAdd(n1, n2))
		m.addQuad(a, b, c, d, nu, u0, v0, u1, v1)
		return
	}
	if l1 >= 1e-12 {
		m.addTriFlat(a, b, c, u0, v0, u1, v0, u1, v1)
	}
	if l2 >= 1e-12 {
		m.addTriFlat(a, c, d, u0, v0, u1, v1, u0, v1)
	}
}

func (m *mcrgtSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
		return
	}
	sx := x1 - x0
	sy := y1 - y0
	sz := z1 - z0
	// +Z front
	m.addQuad(mcrgtVec3{x0, y0, z1}, mcrgtVec3{x1, y0, z1}, mcrgtVec3{x1, y1, z1}, mcrgtVec3{x0, y1, z1}, mcrgtVec3{0, 0, 1}, 0, 0, sx, sy)
	// -Z back
	m.addQuad(mcrgtVec3{x1, y0, z0}, mcrgtVec3{x0, y0, z0}, mcrgtVec3{x0, y1, z0}, mcrgtVec3{x1, y1, z0}, mcrgtVec3{0, 0, -1}, 0, 0, sx, sy)
	// +X right
	m.addQuad(mcrgtVec3{x1, y0, z1}, mcrgtVec3{x1, y0, z0}, mcrgtVec3{x1, y1, z0}, mcrgtVec3{x1, y1, z1}, mcrgtVec3{1, 0, 0}, 0, 0, sz, sy)
	// -X left
	m.addQuad(mcrgtVec3{x0, y0, z0}, mcrgtVec3{x0, y0, z1}, mcrgtVec3{x0, y1, z1}, mcrgtVec3{x0, y1, z0}, mcrgtVec3{-1, 0, 0}, 0, 0, sz, sy)
	// +Y top
	m.addQuad(mcrgtVec3{x0, y1, z1}, mcrgtVec3{x1, y1, z1}, mcrgtVec3{x1, y1, z0}, mcrgtVec3{x0, y1, z0}, mcrgtVec3{0, 1, 0}, 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(mcrgtVec3{x0, y0, z0}, mcrgtVec3{x1, y0, z0}, mcrgtVec3{x1, y0, z1}, mcrgtVec3{x0, y0, z1}, mcrgtVec3{0, -1, 0}, 0, 0, sx, sz)
}

// addBoxXform adds an axis-aligned box transformed by fn (must be orientation-preserving, e.g. rotation).
func (m *mcrgtSubmesh) addBoxXform(x0, y0, z0, x1, y1, z1 float64, fn func(mcrgtVec3) mcrgtVec3) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
		return
	}
	sx := x1 - x0
	sy := y1 - y0
	sz := z1 - z0
	p000 := fn(mcrgtVec3{x0, y0, z0})
	p100 := fn(mcrgtVec3{x1, y0, z0})
	p110 := fn(mcrgtVec3{x1, y1, z0})
	p010 := fn(mcrgtVec3{x0, y1, z0})
	p001 := fn(mcrgtVec3{x0, y0, z1})
	p101 := fn(mcrgtVec3{x1, y0, z1})
	p111 := fn(mcrgtVec3{x1, y1, z1})
	p011 := fn(mcrgtVec3{x0, y1, z1})

	m.addQuadFlat(p001, p101, p111, p011, 0, 0, sx, sy) // +Z
	m.addQuadFlat(p100, p000, p010, p110, 0, 0, sx, sy) // -Z
	m.addQuadFlat(p101, p100, p110, p111, 0, 0, sz, sy) // +X
	m.addQuadFlat(p000, p001, p011, p010, 0, 0, sz, sy) // -X
	m.addQuadFlat(p011, p111, p110, p010, 0, 0, sx, sz) // +Y
	m.addQuadFlat(p000, p100, p101, p001, 0, 0, sx, sz) // -Y
}

// addPrismX extrudes a 2D polygon in the (y, z) plane from x0 to x1.
// Profile points must be ordered counter-clockwise when viewed from +X (i.e. (+Z, +Y) -> right-handed around +X).
func (m *mcrgtSubmesh) addPrismX(x0, x1 float64, profile [][2]float64) {
	if len(profile) < 3 {
		return
	}
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if x1-x0 < 1e-6 {
		return
	}
	// Compute signed area in (z, y) to ensure outward winding on +X cap.
	area := 0.0
	for i := range profile {
		j := (i + 1) % len(profile)
		// z = profile[i][1], y = profile[i][0]
		area += profile[i][1]*profile[j][0] - profile[j][1]*profile[i][0]
	}
	pts := profile
	if area > 0 {
		// Reverse so (y, z) gives +X normal on fan.
		pts = make([][2]float64, len(profile))
		for i := range profile {
			pts[i] = profile[len(profile)-1-i]
		}
	}
	n := len(pts)
	// Side quads
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		a := mcrgtVec3{x0, pts[i][0], pts[i][1]}
		b := mcrgtVec3{x1, pts[i][0], pts[i][1]}
		c := mcrgtVec3{x1, pts[j][0], pts[j][1]}
		d := mcrgtVec3{x0, pts[j][0], pts[j][1]}
		m.addQuadFlat(b, a, d, c, x1-x0, 0, 0, math.Hypot(pts[j][0]-pts[i][0], pts[j][1]-pts[i][1]))
	}
	// +X cap (fan from pts[0])
	p0R := mcrgtVec3{x1, pts[0][0], pts[0][1]}
	for i := 1; i+1 < n; i++ {
		p1R := mcrgtVec3{x1, pts[i][0], pts[i][1]}
		p2R := mcrgtVec3{x1, pts[i+1][0], pts[i+1][1]}
		m.addTriFlat(p0R, p1R, p2R, pts[0][1], pts[0][0], pts[i][1], pts[i][0], pts[i+1][1], pts[i+1][0])
	}
	// -X cap (reversed fan)
	p0L := mcrgtVec3{x0, pts[0][0], pts[0][1]}
	for i := 1; i+1 < n; i++ {
		p1L := mcrgtVec3{x0, pts[i][0], pts[i][1]}
		p2L := mcrgtVec3{x0, pts[i+1][0], pts[i+1][1]}
		m.addTriFlat(p0L, p2L, p1L, pts[0][1], pts[0][0], pts[i+1][1], pts[i+1][0], pts[i][1], pts[i][0])
	}
}

func (m *mcrgtSubmesh) addCylinder(p0, p1 mcrgtVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mcrgtSub(p1, p0)
	length := mcrgtLen(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	u, v, w := mcrgtOrthoBasis(axis)
	slope := (r0 - r1) / length

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2.0 * math.Pi
		a1 := t1 * 2.0 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		d0 := mcrgtAdd(mcrgtScale(u, c0), mcrgtScale(v, s0))
		d1 := mcrgtAdd(mcrgtScale(u, c1), mcrgtScale(v, s1))

		q00 := mcrgtAdd(p0, mcrgtScale(d0, r0))
		q10 := mcrgtAdd(p0, mcrgtScale(d1, r0))
		q11 := mcrgtAdd(p1, mcrgtScale(d1, r1))
		q01 := mcrgtAdd(p1, mcrgtScale(d0, r1))

		n0 := mcrgtUnit(mcrgtAdd(d0, mcrgtScale(w, slope)))
		n1 := mcrgtUnit(mcrgtAdd(d1, mcrgtScale(w, slope)))

		i00 := m.addVertex(q00.x, q00.y, q00.z, n0.x, n0.y, n0.z, t0, 0)
		i10 := m.addVertex(q10.x, q10.y, q10.z, n1.x, n1.y, n1.z, t1, 0)
		i11 := m.addVertex(q11.x, q11.y, q11.z, n1.x, n1.y, n1.z, t1, length)
		i01 := m.addVertex(q01.x, q01.y, q01.z, n0.x, n0.y, n0.z, t0, length)
		m.addTri(i00, i10, i11)
		m.addTri(i00, i11, i01)
	}

	if cap0 && r0 > 1e-6 {
		nw := mcrgtScale(w, -1)
		ic := m.addVertex(p0.x, p0.y, p0.z, nw.x, nw.y, nw.z, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			d := mcrgtAdd(mcrgtScale(u, c), mcrgtScale(v, s))
			pt := mcrgtAdd(p0, mcrgtScale(d, r0))
			ring[i] = m.addVertex(pt.x, pt.y, pt.z, nw.x, nw.y, nw.z, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(ic, ring[j], ring[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		ic := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			d := mcrgtAdd(mcrgtScale(u, c), mcrgtScale(v, s))
			pt := mcrgtAdd(p1, mcrgtScale(d, r1))
			ring[i] = m.addVertex(pt.x, pt.y, pt.z, w.x, w.y, w.z, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(ic, ring[i], ring[j])
		}
	}
}

type mcrgtMatSet struct {
	paint          *mcrgtSubmesh
	accent         *mcrgtSubmesh
	chassis        *mcrgtSubmesh
	chrome         *mcrgtSubmesh
	rubber         *mcrgtSubmesh
	cargo          *mcrgtSubmesh
	bed            *mcrgtSubmesh
	glass          *mcrgtSubmesh
	headlightLit   *mcrgtSubmesh
	headlightUnlit *mcrgtSubmesh
	taillightLit   *mcrgtSubmesh
	taillightUnlit *mcrgtSubmesh
}

func mcrgtNewMatSet() *mcrgtMatSet {
	return &mcrgtMatSet{
		paint:          &mcrgtSubmesh{},
		accent:         &mcrgtSubmesh{},
		chassis:        &mcrgtSubmesh{},
		chrome:         &mcrgtSubmesh{},
		rubber:         &mcrgtSubmesh{},
		cargo:          &mcrgtSubmesh{},
		bed:            &mcrgtSubmesh{},
		glass:          &mcrgtSubmesh{},
		headlightLit:   &mcrgtSubmesh{},
		headlightUnlit: &mcrgtSubmesh{},
		taillightLit:   &mcrgtSubmesh{},
		taillightUnlit: &mcrgtSubmesh{},
	}
}

func (ms *mcrgtMatSet) all() []*mcrgtSubmesh {
	return []*mcrgtSubmesh{
		ms.paint, ms.accent, ms.chassis, ms.chrome, ms.rubber,
		ms.cargo, ms.bed, ms.glass,
		ms.headlightLit, ms.headlightUnlit,
		ms.taillightLit, ms.taillightUnlit,
	}
}

func (ms *mcrgtMatSet) headlight(lit bool) *mcrgtSubmesh {
	if lit {
		return ms.headlightLit
	}
	return ms.headlightUnlit
}

func (ms *mcrgtMatSet) taillight(lit bool) *mcrgtSubmesh {
	if lit {
		return ms.taillightLit
	}
	return ms.taillightUnlit
}

type mcrgtPalette struct {
	paintColor  math3d.Vec4
	paintRough  float32
	paintMetal  float32
	accentColor math3d.Vec4
	accentRough float32
	accentMetal float32
	cargoColor  math3d.Vec4
	cargoRough  float32
	cargoMetal  float32
	bedColor    math3d.Vec4
	bedRough    float32
	bedMetal    float32
	headEmit    math3d.Vec3
	headBase    math3d.Vec4
	tailEmit    math3d.Vec3
	tailBase    math3d.Vec4
}

func mcrgtGetPalette(style, material string, rng *mcrgtRNG) mcrgtPalette {
	jitter := float32(rng.rangeF(-0.015, 0.015))
	clamp01 := func(v float32) float32 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	col := func(r, g, b float32) math3d.Vec4 {
		return math3d.Vec4{X: clamp01(r + jitter), Y: clamp01(g + jitter), Z: clamp01(b + jitter), W: 1}
	}

	p := mcrgtPalette{
		headEmit: math3d.Vec3{X: 3.4, Y: 3.1, Z: 2.5},
		headBase: math3d.Vec4{X: 0.98, Y: 0.96, Z: 0.88, W: 1},
		tailEmit: math3d.Vec3{X: 2.8, Y: 0.35, Z: 0.12},
		tailBase: math3d.Vec4{X: 0.92, Y: 0.18, Z: 0.08, W: 1},
		bedColor: math3d.Vec4{X: 0.42, Y: 0.31, Z: 0.19, W: 1},
		bedRough: 0.82,
		bedMetal: 0.05,
	}

	if style == "scifi" {
		p.headEmit = math3d.Vec3{X: 1.8, Y: 3.2, Z: 4.0}
		p.headBase = math3d.Vec4{X: 0.75, Y: 0.94, Z: 1.0, W: 1}
		p.bedColor = math3d.Vec4{X: 0.26, Y: 0.28, Z: 0.31, W: 1}
		p.bedRough = 0.45
		p.bedMetal = 0.65
	} else if style == "boxvan" {
		p.bedColor = math3d.Vec4{X: 0.52, Y: 0.44, Z: 0.32, W: 1}
		p.bedRough = 0.72
		p.bedMetal = 0.10
	}

	switch material {
	case "desert":
		p.paintColor = col(0.62, 0.54, 0.39)
		p.paintRough = 0.72
		p.paintMetal = 0.12
		p.accentColor = col(0.42, 0.36, 0.26)
		p.accentRough = 0.75
		p.accentMetal = 0.15
		p.cargoColor = col(0.68, 0.60, 0.45)
		p.cargoRough = 0.88
		p.cargoMetal = 0.04
	case "arctic":
		p.paintColor = col(0.80, 0.83, 0.85)
		p.paintRough = 0.58
		p.paintMetal = 0.18
		p.accentColor = col(0.32, 0.38, 0.44)
		p.accentRough = 0.62
		p.accentMetal = 0.25
		p.cargoColor = col(0.84, 0.86, 0.88)
		p.cargoRough = 0.82
		p.cargoMetal = 0.06
	case "white":
		p.paintColor = col(0.90, 0.91, 0.92)
		p.paintRough = 0.32
		p.paintMetal = 0.18
		p.accentColor = col(0.18, 0.34, 0.58)
		p.accentRough = 0.36
		p.accentMetal = 0.22
		p.cargoColor = col(0.88, 0.89, 0.91)
		p.cargoRough = 0.38
		p.cargoMetal = 0.32
	case "express":
		p.paintColor = col(0.14, 0.24, 0.46)
		p.paintRough = 0.30
		p.paintMetal = 0.25
		p.accentColor = col(0.92, 0.68, 0.12)
		p.accentRough = 0.34
		p.accentMetal = 0.20
		p.cargoColor = col(0.92, 0.92, 0.90)
		p.cargoRough = 0.36
		p.cargoMetal = 0.30
	case "titanium":
		p.paintColor = col(0.36, 0.40, 0.45)
		p.paintRough = 0.36
		p.paintMetal = 0.68
		p.accentColor = col(0.84, 0.46, 0.14)
		p.accentRough = 0.38
		p.accentMetal = 0.45
		p.cargoColor = col(0.28, 0.31, 0.36)
		p.cargoRough = 0.40
		p.cargoMetal = 0.62
	case "hazard":
		p.paintColor = col(0.84, 0.56, 0.12)
		p.paintRough = 0.42
		p.paintMetal = 0.35
		p.accentColor = col(0.18, 0.19, 0.21)
		p.accentRough = 0.52
		p.accentMetal = 0.48
		p.cargoColor = col(0.30, 0.32, 0.34)
		p.cargoRough = 0.44
		p.cargoMetal = 0.55
	default: // olive
		p.paintColor = col(0.27, 0.33, 0.21)
		p.paintRough = 0.74
		p.paintMetal = 0.14
		p.accentColor = col(0.19, 0.23, 0.16)
		p.accentRough = 0.76
		p.accentMetal = 0.18
		p.cargoColor = col(0.34, 0.37, 0.26)
		p.cargoRough = 0.90
		p.cargoMetal = 0.03
	}

	if style == "boxvan" && (material == "olive" || material == "desert" || material == "arctic") {
		p.cargoRough = 0.42
		p.cargoMetal = 0.30
	}
	if style == "scifi" && (material == "olive" || material == "desert" || material == "white") {
		p.cargoRough = 0.40
		p.cargoMetal = 0.55
	}
	return p
}

// mcrgtLayout holds derived vehicle coordinates along X, Y, Z.
type mcrgtLayout struct {
	L, W, H     float64
	halfW       float64
	zMin, zMax  float64
	wheelR      float64
	wheelW      float64
	axleY       float64
	chassisBotY float64
	chassisTopY float64
	bedFloorY   float64
	cabRearZ    float64
	cabFrontZ   float64
	cargoRearZ  float64
	cargoFrontZ float64
	axleZs      []float64
	railHalfX   float64
}

func mcrgtComputeLayout(cfg mcrgtConfig) mcrgtLayout {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	halfW := W * 0.5
	zMin := -L * 0.5
	zMax := L * 0.5

	// Wheel radius scales with height and length, clamped to realistic proportions.
	wheelR := math.Min(H*0.185, L*0.078)
	if cfg.style == "boxvan" {
		wheelR = math.Min(H*0.155, L*0.070)
	} else if cfg.style == "scifi" {
		wheelR = math.Min(H*0.20, L*0.082)
	}
	wheelW := W * 0.155
	if cfg.style == "scifi" {
		wheelW = W * 0.185
	}

	axleY := wheelR
	chassisBotY := wheelR * 1.18
	chassisTopY := chassisBotY + math.Max(0.18, H*0.065)
	bedFloorY := chassisTopY + math.Max(0.08, H*0.035)
	if cfg.style == "boxvan" {
		chassisBotY = wheelR * 1.10
		chassisTopY = chassisBotY + math.Max(0.16, H*0.055)
		bedFloorY = chassisTopY + math.Max(0.10, H*0.04)
	}

	var cabFrontZ, cabRearZ, cargoFrontZ, cargoRearZ float64
	switch cfg.style {
	case "boxvan":
		cabFrontZ = zMax - L*0.025
		cabRearZ = zMax - L*0.295
		cargoFrontZ = cabRearZ - L*0.022
		cargoRearZ = zMin + L*0.020
	case "scifi":
		cabFrontZ = zMax - L*0.045
		cabRearZ = zMax - L*0.340
		cargoFrontZ = cabRearZ - L*0.025
		cargoRearZ = zMin + L*0.028
	default: // military
		cabFrontZ = zMax - L*0.040
		cabRearZ = zMax - L*0.375
		cargoFrontZ = cabRearZ - L*0.024
		cargoRearZ = zMin + L*0.030
	}

	// Axle Z positions
	frontAxleZ := zMax - L*0.175
	if cfg.style == "boxvan" {
		frontAxleZ = zMax - L*0.165
	}
	var axleZs []float64
	if cfg.axles == 2 {
		rearAxleZ := zMin + L*0.23
		axleZs = []float64{frontAxleZ, rearAxleZ}
	} else {
		rearMidZ := zMin + L*0.335
		rearBackZ := zMin + L*0.145
		// Ensure tandem wheels don't overlap.
		minGap := wheelR * 2.22
		if rearMidZ-rearBackZ < minGap {
			center := (rearMidZ + rearBackZ) * 0.5
			rearMidZ = center + minGap*0.5
			rearBackZ = center - minGap*0.5
		}
		axleZs = []float64{frontAxleZ, rearMidZ, rearBackZ}
	}

	railHalfX := W * 0.21

	return mcrgtLayout{
		L:           L,
		W:           W,
		H:           H,
		halfW:       halfW,
		zMin:        zMin,
		zMax:        zMax,
		wheelR:      wheelR,
		wheelW:      wheelW,
		axleY:       axleY,
		chassisBotY: chassisBotY,
		chassisTopY: chassisTopY,
		bedFloorY:   bedFloorY,
		cabRearZ:    cabRearZ,
		cabFrontZ:   cabFrontZ,
		cargoRearZ:  cargoRearZ,
		cargoFrontZ: cargoFrontZ,
		axleZs:      axleZs,
		railHalfX:   railHalfX,
	}
}

func mcrgtBuildWheel(ms *mcrgtMatSet, cx, cy, cz, r, w float64, sideSign float64, style string, phase float64) {
	// sideSign: +1 for +X side (outboard face at +X), -1 for -X side (outboard face at -X)
	xIn := cx - sideSign*w*0.5
	xOut := cx + sideSign*w*0.5
	rimR := r * 0.56
	if style == "boxvan" {
		rimR = r * 0.60
	} else if style == "scifi" {
		rimR = r * 0.52
	}

	// Main tire carcass with chamfered shoulders (3 axial segments along X)
	shoulder := w * 0.14
	rShoulder := r * 0.94
	xA := xIn
	xB := xIn + sideSign*shoulder
	xC := xOut - sideSign*shoulder
	xD := xOut

	pA := mcrgtVec3{xA, cy, cz}
	pB := mcrgtVec3{xB, cy, cz}
	pC := mcrgtVec3{xC, cy, cz}
	pD := mcrgtVec3{xD, cy, cz}

	segs := 24
	// Inboard sidewall bevel -> tread crown -> outboard sidewall bevel
	ms.rubber.addCylinder(pA, pB, rShoulder, r, segs, true, false)
	ms.rubber.addCylinder(pB, pC, r, r, segs, false, false)
	ms.rubber.addCylinder(pC, pD, r, rShoulder, segs, false, true)

	// Circumferential heavy tread lug blocks
	lugCount := 18
	if style == "boxvan" {
		lugCount = 20
	} else if style == "scifi" {
		lugCount = 16
	}
	lugDepth := r * 0.048
	if style == "boxvan" {
		lugDepth = r * 0.025
	} else if style == "scifi" {
		lugDepth = r * 0.062
	}
	lugArc := (2.0 * math.Pi / float64(lugCount)) * 0.42
	for i := 0; i < lugCount; i++ {
		ang := phase + float64(i)*2.0*math.Pi/float64(lugCount)
		// Stagger left/right tread blocks
		subShift := 0.0
		if i%2 == 1 {
			subShift = lugArc * 0.35
		}
		for _, band := range [][2]float64{
			{-0.38, -0.06},
			{0.06, 0.38},
		} {
			xa := cx + band[0]*w
			xb := cx + band[1]*w
			a0 := ang + subShift - lugArc*0.5
			a1 := ang + subShift + lugArc*0.5
			rIn := r - 0.008
			rOut := r + lugDepth
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			// Build lug prism from (xa..xb) between angles a0..a1 and rIn..rOut
			p00 := mcrgtVec3{xa, cy + rIn*s0, cz + rIn*c0}
			p01 := mcrgtVec3{xa, cy + rOut*s0, cz + rOut*c0}
			p11 := mcrgtVec3{xa, cy + rOut*s1, cz + rOut*c1}
			p10 := mcrgtVec3{xa, cy + rIn*s1, cz + rIn*c1}
			q00 := mcrgtVec3{xb, cy + rIn*s0, cz + rIn*c0}
			q01 := mcrgtVec3{xb, cy + rOut*s0, cz + rOut*c0}
			q11 := mcrgtVec3{xb, cy + rOut*s1, cz + rOut*c1}
			q10 := mcrgtVec3{xb, cy + rIn*s1, cz + rIn*c1}
			// Outer tread face
			ms.rubber.addQuadFlat(p01, q01, q11, p11, 0, 0, 1, 1)
			// Leading & trailing faces
			ms.rubber.addQuadFlat(p00, q00, q01, p01, 0, 0, 1, 1)
			ms.rubber.addQuadFlat(q10, p10, p11, q11, 0, 0, 1, 1)
			// Side faces
			ms.rubber.addQuadFlat(p10, p00, p01, p11, 0, 0, 1, 1)
			ms.rubber.addQuadFlat(q00, q10, q11, q01, 0, 0, 1, 1)
		}
	}

	// Wheel rim dish (recessed hub)
	rimSub := ms.chassis
	if style == "boxvan" {
		rimSub = ms.chrome
	}
	rimOut := xOut + sideSign*0.012
	rimIn := xIn - sideSign*0.012
	rimSub.addCylinder(mcrgtVec3{rimIn, cy, cz}, mcrgtVec3{rimOut, cy, cz}, rimR, rimR, 18, true, true)

	// Center axle hubcap
	hubOut := rimOut + sideSign*0.055
	ms.chrome.addCylinder(mcrgtVec3{rimOut - sideSign*0.01, cy, cz}, mcrgtVec3{hubOut, cy, cz}, rimR*0.36, rimR*0.28, 12, false, true)

	// Ring of lug nuts on outboard face
	lugRingR := rimR * 0.64
	nutR := rimR * 0.065
	nutCount := 8
	for i := 0; i < nutCount; i++ {
		a := float64(i) * 2.0 * math.Pi / float64(nutCount)
		ny := cy + lugRingR*math.Sin(a)
		nz := cz + lugRingR*math.Cos(a)
		ms.chrome.addCylinder(
			mcrgtVec3{rimOut - sideSign*0.005, ny, nz},
			mcrgtVec3{rimOut + sideSign*0.025, ny, nz},
			nutR, nutR*0.85, 6, false, true,
		)
	}
}

func mcrgtBuildChassisAndUndercarriage(ms *mcrgtMatSet, lay mcrgtLayout, cfg mcrgtConfig, rng *mcrgtRNG) {
	railW := math.Max(0.08, lay.W*0.042)
	railX := lay.railHalfX

	// Twin longitudinal ladder frame rails
	for _, sx := range []float64{-1, 1} {
		cx := sx * railX
		ms.chassis.addBox(cx-railW*0.5, lay.chassisBotY, lay.zMin+0.12, cx+railW*0.5, lay.chassisTopY, lay.zMax-0.12)
	}

	// Cross-members along the ladder frame
	crossCount := 7
	for i := 0; i < crossCount; i++ {
		t := float64(i) / float64(crossCount-1)
		z := (lay.zMin + 0.22) + t*(lay.L-0.44)
		ms.chassis.addBox(-railX+railW*0.4, lay.chassisBotY+0.02, z-0.05, railX-railW*0.4, lay.chassisTopY-0.02, z+0.05)
	}

	// Axles, differential pumpkins, leaf springs, and wheels
	wheelCenterX := lay.halfW - lay.wheelW*0.52
	phase := rng.rangeF(0, math.Pi*0.25)
	for ai, az := range lay.axleZs {
		// Solid axle tube
		axleR := lay.wheelR * 0.13
		ms.chassis.addCylinder(
			mcrgtVec3{-wheelCenterX, lay.axleY, az},
			mcrgtVec3{wheelCenterX, lay.axleY, az},
			axleR, axleR, 12, true, true,
		)
		// Differential pumpkin (slightly offset on front axle, centered on rear axles)
		diffX := 0.0
		if ai == 0 {
			diffX = lay.W * 0.08
		}
		diffR := axleR * 2.1
		ms.chassis.addCylinder(
			mcrgtVec3{diffX, lay.axleY, az - diffR*0.85},
			mcrgtVec3{diffX, lay.axleY, az + diffR*0.85},
			diffR*0.85, diffR*0.85, 10, true, true,
		)
		ms.chassis.addBox(diffX-diffR*0.72, lay.axleY-diffR*0.72, az-diffR*0.65, diffX+diffR*0.72, lay.axleY+diffR*0.72, az+diffR*0.65)

		// Leaf-spring suspension packs connecting axle to chassis rails
		springHalfZ := lay.wheelR * 0.82
		for _, sx := range []float64{-1, 1} {
			rx := sx * railX
			ms.chassis.addBox(rx-0.045, lay.axleY+axleR*0.7, az-springHalfZ, rx+0.045, lay.chassisBotY+0.02, az+springHalfZ)
			// Shock absorber strut
			ms.chrome.addCylinder(
				mcrgtVec3{rx + sx*0.08, lay.axleY + axleR*0.5, az + 0.09},
				mcrgtVec3{rx + sx*0.04, lay.chassisTopY, az + 0.03},
				0.028, 0.028, 8, true, true,
			)
		}

		// Left and right heavy treaded wheels
		mcrgtBuildWheel(ms, -wheelCenterX, lay.axleY, az, lay.wheelR, lay.wheelW, -1, cfg.style, phase+float64(ai)*0.3)
		mcrgtBuildWheel(ms, wheelCenterX, lay.axleY, az, lay.wheelR, lay.wheelW, 1, cfg.style, phase+float64(ai)*0.3+0.15)
	}

	// Longitudinal driveshaft connecting front/mid/rear differentials
	if len(lay.axleZs) >= 2 {
		zFront := lay.axleZs[0]
		zBack := lay.axleZs[len(lay.axleZs)-1]
		ms.chassis.addCylinder(
			mcrgtVec3{0, lay.axleY + lay.wheelR*0.18, zBack},
			mcrgtVec3{0, lay.axleY + lay.wheelR*0.26, zFront - 0.15},
			0.045, 0.045, 10, true, true,
		)
	}

	// Front bumper assembly
	bumpY0 := lay.chassisBotY - 0.06
	bumpY1 := lay.chassisTopY + 0.10
	switch cfg.style {
	case "scifi":
		// Angled armored ram bumper
		ms.chassis.addBox(-lay.halfW*0.98, bumpY0, lay.zMax-0.22, lay.halfW*0.98, bumpY1+0.08, lay.zMax)
		ms.accent.addBox(-lay.halfW*0.75, bumpY0+0.05, lay.zMax-0.02, lay.halfW*0.75, bumpY1+0.02, lay.zMax+0.05)
	case "boxvan":
		// Wrap-around commercial bumper with step cutout
		ms.chassis.addBox(-lay.halfW*0.96, bumpY0, lay.zMax-0.16, lay.halfW*0.96, bumpY1, lay.zMax)
		ms.rubber.addBox(-lay.halfW*0.97, bumpY0+0.04, lay.zMax-0.18, -lay.halfW*0.86, bumpY1-0.02, lay.zMax+0.02)
		ms.rubber.addBox(lay.halfW*0.86, bumpY0+0.04, lay.zMax-0.18, lay.halfW*0.97, bumpY1-0.02, lay.zMax+0.02)
	default: // military
		// Heavy steel channel bumper + tow shackles + central winch drum
		ms.chassis.addBox(-lay.halfW*0.96, bumpY0, lay.zMax-0.20, lay.halfW*0.96, bumpY1, lay.zMax)
		for _, sx := range []float64{-1, 1} {
			tx := sx * lay.railHalfX
			ms.chrome.addBox(tx-0.05, bumpY0+0.06, lay.zMax, tx+0.05, bumpY1-0.04, lay.zMax+0.11)
		}
		// Winch drum in center
		ms.chrome.addCylinder(
			mcrgtVec3{-0.22, (bumpY0 + bumpY1) * 0.5, lay.zMax - 0.04},
			mcrgtVec3{0.22, (bumpY0 + bumpY1) * 0.5, lay.zMax - 0.04},
			0.10, 0.10, 12, true, true,
		)
	}

	// Rear bumper bar, mudflaps, and taillights
	rearBumpY0 := lay.chassisBotY - 0.04
	rearBumpY1 := lay.chassisTopY + 0.02
	ms.chassis.addBox(-lay.halfW*0.94, rearBumpY0, lay.zMin, lay.halfW*0.94, rearBumpY1, lay.zMin+0.14)
	// Rear rubber mudflaps behind rearmost wheels
	rearmostZ := lay.axleZs[len(lay.axleZs)-1]
	flapZ := rearmostZ - lay.wheelR*1.06
	if flapZ < lay.zMin+0.08 {
		flapZ = lay.zMin + 0.08
	}
	for _, sx := range []float64{-1, 1} {
		wx := sx * wheelCenterX
		ms.rubber.addBox(wx-lay.wheelW*0.54, lay.wheelR*0.26, flapZ-0.02, wx+lay.wheelW*0.54, lay.chassisTopY, flapZ+0.02)
	}
	// Rear taillights on bumper
	tailSub := ms.taillight(cfg.lit)
	for _, sx := range []float64{-1, 1} {
		tx := sx * lay.halfW * 0.76
		ms.chassis.addBox(tx-0.14, rearBumpY0+0.02, lay.zMin-0.02, tx+0.14, rearBumpY1-0.02, lay.zMin+0.02)
		tailSub.addBox(tx-0.11, rearBumpY0+0.04, lay.zMin-0.035, tx+0.11, rearBumpY1-0.04, lay.zMin-0.005)
	}

	// Side-mounted fuel tank (left side -X) and battery/tool box (right side +X) between front and first rear axle
	midZ := (lay.axleZs[0] + lay.axleZs[1]) * 0.5
	gapLen := lay.axleZs[0] - lay.axleZs[1] - lay.wheelR*2.35
	if gapLen > 0.45 {
		tankLen := math.Min(gapLen*0.72, 1.35)
		tankR := math.Min(lay.chassisBotY*0.32, 0.28)
		tankY := lay.chassisBotY - tankR*0.25
		tankX := -(railX + tankR*1.12)
		if cfg.style == "scifi" {
			// Armored faceted fuel cell pod on both sides
			for _, sx := range []float64{-1, 1} {
				px := sx * (railX + tankR*1.15)
				ms.chassis.addBox(px-tankR*0.95, tankY-tankR*0.85, midZ-tankLen*0.5, px+tankR*0.95, tankY+tankR*0.85, midZ+tankLen*0.5)
				ms.accent.addBox(px-tankR*0.98, tankY-0.06, midZ-tankLen*0.42, px+tankR*0.98, tankY+0.06, midZ+tankLen*0.42)
			}
		} else {
			// Cylindrical fuel tank on -X with chrome straps
			ms.chassis.addCylinder(
				mcrgtVec3{tankX, tankY, midZ - tankLen*0.5},
				mcrgtVec3{tankX, tankY, midZ + tankLen*0.5},
				tankR, tankR, 16, true, true,
			)
			for _, fz := range []float64{midZ - tankLen*0.32, midZ + tankLen*0.32} {
				ms.chrome.addCylinder(
					mcrgtVec3{tankX, tankY, fz - 0.025},
					mcrgtVec3{tankX, tankY, fz + 0.025},
					tankR+0.015, tankR+0.015, 16, false, false,
				)
			}
			// Filler neck cap
			ms.chrome.addCylinder(
				mcrgtVec3{tankX - tankR*0.3, tankY + tankR*0.85, midZ + tankLen*0.22},
				mcrgtVec3{tankX - tankR*0.3, tankY + tankR*1.12, midZ + tankLen*0.22},
				0.045, 0.045, 10, true, true,
			)
			// Tool/battery box on +X
			boxX := railX + tankR*0.95
			ms.chassis.addBox(boxX-tankR*0.75, tankY-tankR*0.72, midZ-tankLen*0.42, boxX+tankR*0.75, tankY+tankR*0.78, midZ+tankLen*0.42)
			ms.chrome.addBox(boxX+tankR*0.72, tankY+tankR*0.15, midZ-0.12, boxX+tankR*0.80, tankY+tankR*0.28, midZ+0.12)
		}
	}

	// Vertical exhaust stack(s) behind the cab
	stackZ := (lay.cabRearZ + lay.cargoFrontZ) * 0.5
	stackTopY := lay.H * 0.94
	if cfg.style == "boxvan" {
		stackTopY = lay.H * 0.86
	}
	stackSides := []float64{1}
	if cfg.style == "scifi" {
		stackSides = []float64{-1, 1}
	}
	for _, sx := range stackSides {
		ex := sx * (lay.halfW * 0.82)
		ms.chrome.addCylinder(
			mcrgtVec3{ex, lay.chassisTopY, stackZ},
			mcrgtVec3{ex, stackTopY, stackZ},
			0.055, 0.055, 12, true, true,
		)
		// Heat shield shroud around mid-section
		ms.chassis.addCylinder(
			mcrgtVec3{ex, lay.chassisTopY + 0.25, stackZ},
			mcrgtVec3{ex, lay.chassisTopY + (stackTopY-lay.chassisTopY)*0.62, stackZ},
			0.082, 0.082, 12, true, true,
		)
		// Angled exhaust tip
		ms.chrome.addCylinder(
			mcrgtVec3{ex, stackTopY - 0.02, stackZ},
			mcrgtVec3{ex + sx*0.09, stackTopY + 0.14, stackZ - 0.06},
			0.052, 0.048, 10, false, true,
		)
	}
}

func mcrgtBuildCab(ms *mcrgtMatSet, lay mcrgtLayout, cfg mcrgtConfig, rng *mcrgtRNG) {
	cabW := lay.W * 0.90
	cabHalfW := cabW * 0.5
	cabBotY := lay.chassisTopY + 0.04
	headSub := ms.headlight(cfg.lit)
	tailSub := ms.taillight(cfg.lit)

	switch cfg.style {
	case "boxvan":
		// Cab-over-engine (COE) commercial delivery cab
		cabTopY := lay.H * 0.78
		z0 := lay.cabRearZ
		z1 := lay.cabFrontZ
		noseZ := z1 - 0.18
		beltY := cabBotY + (cabTopY-cabBotY)*0.48

		// Side profile of COE cab (slight aerodynamic slope on windshield)
		profile := [][2]float64{
			{cabBotY, z0},
			{cabBotY, z1},
			{beltY, z1},
			{cabTopY - 0.10, noseZ},
			{cabTopY, noseZ - 0.16},
			{cabTopY, z0},
		}
		ms.paint.addPrismX(-cabHalfW, cabHalfW, profile)

		// Lower accent livery stripe around cab
		ms.accent.addBox(-cabHalfW-0.01, cabBotY+0.12, z0+0.04, cabHalfW+0.01, cabBotY+0.28, z1-0.02)

		// Front recessed louvered radiator grille
		grilleW := cabHalfW * 0.78
		ms.chassis.addBox(-grilleW, cabBotY+0.16, z1-0.01, grilleW, beltY-0.08, z1+0.03)
		slats := 5
		for i := 0; i < slats; i++ {
			sy := cabBotY + 0.22 + float64(i)*(beltY-cabBotY-0.34)/float64(slats-1)
			ms.chrome.addBox(-grilleW*0.92, sy-0.015, z1+0.01, grilleW*0.92, sy+0.015, z1+0.045)
		}

		// Wide commercial windshield
		wsW := cabHalfW * 0.88
		wsP0 := mcrgtVec3{-wsW, beltY + 0.06, z1 + 0.005}
		wsP1 := mcrgtVec3{wsW, beltY + 0.06, z1 + 0.005}
		wsP2 := mcrgtVec3{wsW, cabTopY - 0.14, noseZ + 0.015}
		wsP3 := mcrgtVec3{-wsW, cabTopY - 0.14, noseZ + 0.015}
		ms.glass.addQuadFlat(wsP0, wsP1, wsP2, wsP3, 0, 0, 1, 1)

		// Side cab windows & door handles
		for _, sx := range []float64{-1, 1} {
			wx := sx * (cabHalfW + 0.008)
			ms.glass.addBox(wx-0.008, beltY+0.06, z0+0.24, wx+0.008, cabTopY-0.16, noseZ-0.04)
			ms.chrome.addBox(wx-0.02, beltY-0.16, z0+0.28, wx+0.02, beltY-0.10, z0+0.44)
			// Entry step below door
			ms.chassis.addBox(sx*(cabHalfW-0.14), lay.chassisBotY-0.12, z0+0.25, sx*(cabHalfW+0.04), lay.chassisBotY-0.05, z1-0.35)
		}

		// Aerodynamic roof wind deflector fairing bridging to the taller cargo box
		fairTopY := lay.H * 0.97
		fairProf := [][2]float64{
			{cabTopY - 0.02, z0},
			{cabTopY - 0.02, noseZ - 0.10},
			{fairTopY, z0 + 0.12},
			{fairTopY, z0},
		}
		ms.paint.addPrismX(-cabHalfW*0.92, cabHalfW*0.92, fairProf)

		// Rectangular commercial headlights
		for _, sx := range []float64{-1, 1} {
			hx := sx * (cabHalfW * 0.78)
			ms.chassis.addBox(hx-0.14, cabBotY+0.12, z1-0.01, hx+0.14, cabBotY+0.30, z1+0.035)
			headSub.addBox(hx-0.11, cabBotY+0.15, z1+0.01, hx+0.11, cabBotY+0.27, z1+0.045)
		}

		// Roof amber clearance lights
		for _, fx := range []float64{-0.72, -0.24, 0.0, 0.24, 0.72} {
			cx := fx * cabHalfW
			tailSub.addBox(cx-0.045, cabTopY-0.02, noseZ-0.14, cx+0.045, cabTopY+0.04, noseZ-0.06)
		}

		// Tall dual-arm commercial side mirrors
		mcrgtBuildSideMirrors(ms, cabHalfW, beltY+0.15, cabTopY-0.22, noseZ-0.05, 0.24, 0.36, 0.15, false)

	case "scifi":
		// Faceted armored planetary logistics cab
		cabTopY := lay.H * 0.84
		z0 := lay.cabRearZ
		z1 := lay.cabFrontZ
		prowZ := z1 - 0.36
		beltY := cabBotY + (cabTopY-cabBotY)*0.45

		// Main armored cab hull with sloped ballistic nose and chamfered roof
		profile := [][2]float64{
			{cabBotY, z0},
			{cabBotY + 0.12, z1},
			{beltY, z1 - 0.10},
			{cabTopY - 0.12, prowZ},
			{cabTopY, prowZ - 0.28},
			{cabTopY, z0},
		}
		ms.paint.addPrismX(-cabHalfW, cabHalfW, profile)

		// Upper shoulder armor plates
		ms.accent.addBox(-cabHalfW-0.05, cabBotY+0.08, z0+0.12, cabHalfW+0.05, beltY-0.05, z1-0.35)

		// Slotted hexagonal/armored front intake grille
		grilleW := cabHalfW * 0.66
		ms.chassis.addBox(-grilleW, cabBotY+0.14, z1-0.08, grilleW, beltY-0.08, z1+0.02)
		for i := 0; i < 4; i++ {
			sy := cabBotY + 0.20 + float64(i)*(beltY-cabBotY-0.34)/3.0
			ms.accent.addBox(-grilleW*0.90, sy-0.018, z1-0.02, grilleW*0.90, sy+0.018, z1+0.04)
		}

		// Narrow armored viewport windshield with center mullion
		wsW := cabHalfW * 0.82
		wsP0 := mcrgtVec3{-wsW, beltY + 0.08, z1 - 0.12}
		wsP1 := mcrgtVec3{wsW, beltY + 0.08, z1 - 0.12}
		wsP2 := mcrgtVec3{wsW, cabTopY - 0.16, prowZ + 0.02}
		wsP3 := mcrgtVec3{-wsW, cabTopY - 0.16, prowZ + 0.02}
		ms.glass.addQuadFlat(wsP0, wsP1, wsP2, wsP3, 0, 0, 1, 1)
		// Center armor mullion
		ms.chassis.addBox(-0.045, beltY+0.06, prowZ-0.02, 0.045, cabTopY-0.12, z1-0.10)

		// Side armored slit windows & illuminated accent strips
		for _, sx := range []float64{-1, 1} {
			wx := sx * (cabHalfW + 0.01)
			ms.glass.addBox(wx-0.01, beltY+0.08, z0+0.30, wx+0.01, cabTopY-0.20, prowZ-0.05)
			headSub.addBox(wx-0.018, beltY-0.04, z0+0.16, wx+0.018, beltY+0.01, z1-0.42)
		}

		// Angular LED light bars
		for _, sx := range []float64{-1, 1} {
			hx := sx * (cabHalfW * 0.72)
			ms.chassis.addBox(hx-0.22, beltY-0.16, z1-0.12, hx+0.22, beltY-0.03, z1+0.01)
			headSub.addBox(hx-0.18, beltY-0.13, z1-0.04, hx+0.18, beltY-0.06, z1+0.025)
		}

		// Roof sensor pod & lidar dome
		ms.chassis.addBox(-cabHalfW*0.42, cabTopY, z0+0.25, cabHalfW*0.42, cabTopY+0.18, prowZ-0.28)
		ms.chrome.addCylinder(
			mcrgtVec3{0, cabTopY + 0.18, z0 + 0.55},
			mcrgtVec3{0, cabTopY + 0.34, z0 + 0.55},
			0.11, 0.09, 14, true, true,
		)
		headSub.addCylinder(
			mcrgtVec3{0, cabTopY + 0.24, z0 + 0.55},
			mcrgtVec3{0, cabTopY + 0.29, z0 + 0.55},
			0.115, 0.115, 14, false, false,
		)

		// Camera-wing side mirror pods
		mcrgtBuildSideMirrors(ms, cabHalfW, beltY+0.12, beltY+0.26, prowZ-0.10, 0.28, 0.14, 0.10, true)

	default: // military
		// Rugged tactical 6x6 cab with protruding engine hood, brush guard, split windshield & roof hatch
		cabTopY := lay.H * 0.84
		z0 := lay.cabRearZ
		z1 := lay.cabFrontZ
		hoodLen := (z1 - z0) * 0.42
		hoodRearZ := z1 - hoodLen
		hoodTopY := cabBotY + (cabTopY-cabBotY)*0.52
		beltY := hoodTopY - 0.04

		// Rear cab enclosure
		cabProf := [][2]float64{
			{cabBotY, z0},
			{cabBotY, hoodRearZ + 0.08},
			{hoodTopY, hoodRearZ + 0.08},
			{cabTopY - 0.04, hoodRearZ - 0.16},
			{cabTopY, hoodRearZ - 0.24},
			{cabTopY, z0},
		}
		ms.paint.addPrismX(-cabHalfW, cabHalfW, cabProf)

		// Protruding tapered engine hood
		hoodHalfW := cabHalfW * 0.68
		ms.paint.addBox(-hoodHalfW, cabBotY, hoodRearZ, hoodHalfW, hoodTopY, z1)
		// Front fenders flanking the hood over front wheels
		for _, sx := range []float64{-1, 1} {
			fIn := sx * hoodHalfW
			fOut := sx * lay.halfW * 0.96
			x0, x1 := math.Min(fIn, fOut), math.Max(fIn, fOut)
			ms.paint.addBox(x0, hoodTopY-0.28, hoodRearZ-0.12, x1, hoodTopY-0.18, z1-0.05)
			// Sloped front fender lip
			ms.chassis.addBox(x0, cabBotY+0.12, z1-0.10, x1, hoodTopY-0.24, z1-0.02)
		}

		// Slatted radiator grille & armored brush guard
		grilleW := hoodHalfW * 0.84
		ms.chassis.addBox(-grilleW, cabBotY+0.10, z1-0.01, grilleW, hoodTopY-0.10, z1+0.03)
		for i := 0; i < 6; i++ {
			gx := -grilleW*0.86 + float64(i)*(grilleW*1.72)/5.0
			ms.accent.addBox(gx-0.018, cabBotY+0.14, z1+0.02, gx+0.018, hoodTopY-0.14, z1+0.045)
		}
		// Tubular steel brush guard in front of grille & headlights
		guardZ := z1 + 0.09
		for _, gy := range []float64{cabBotY + 0.14, hoodTopY - 0.14} {
			ms.chassis.addCylinder(
				mcrgtVec3{-lay.halfW * 0.88, gy, guardZ},
				mcrgtVec3{lay.halfW * 0.88, gy, guardZ},
				0.025, 0.025, 8, true, true,
			)
		}
		for _, sx := range []float64{-1, -0.45, 0.45, 1} {
			bx := sx * lay.halfW * 0.88
			ms.chassis.addCylinder(
				mcrgtVec3{bx, cabBotY + 0.02, guardZ},
				mcrgtVec3{bx, hoodTopY - 0.10, guardZ},
				0.025, 0.025, 8, true, true,
			)
		}

		// Split-pane raked windshield + center divider + sun visor brow
		wsW := cabHalfW * 0.86
		wsP0 := mcrgtVec3{-wsW, hoodTopY + 0.06, hoodRearZ + 0.08}
		wsP1 := mcrgtVec3{wsW, hoodTopY + 0.06, hoodRearZ + 0.08}
		wsP2 := mcrgtVec3{wsW, cabTopY - 0.10, hoodRearZ - 0.13}
		wsP3 := mcrgtVec3{-wsW, cabTopY - 0.10, hoodRearZ - 0.13}
		ms.glass.addQuadFlat(wsP0, wsP1, wsP2, wsP3, 0, 0, 1, 1)
		ms.paint.addBox(-0.035, hoodTopY+0.04, hoodRearZ-0.15, 0.035, cabTopY-0.06, hoodRearZ+0.10)
		// Sun visor brow
		ms.accent.addBox(-cabHalfW*0.92, cabTopY-0.06, hoodRearZ-0.22, cabHalfW*0.92, cabTopY-0.01, hoodRearZ+0.04)

		// Side windows, door handles, grab bars & steps
		for _, sx := range []float64{-1, 1} {
			wx := sx * (cabHalfW + 0.008)
			ms.glass.addBox(wx-0.008, beltY+0.12, z0+0.18, wx+0.008, cabTopY-0.14, hoodRearZ-0.16)
			ms.chrome.addBox(wx-0.02, beltY-0.06, z0+0.24, wx+0.02, beltY, z0+0.38)
			// Vertical grab handle behind door
			ms.chassis.addCylinder(
				mcrgtVec3{sx * (cabHalfW + 0.045), beltY - 0.30, z0 + 0.10},
				mcrgtVec3{sx * (cabHalfW + 0.045), beltY + 0.35, z0 + 0.10},
				0.016, 0.016, 8, true, true,
			)
			// Stirrup entry step
			ms.chassis.addBox(sx*(cabHalfW-0.10), lay.chassisBotY-0.14, z0+0.22, sx*(cabHalfW+0.06), lay.chassisBotY-0.08, hoodRearZ-0.15)
		}

		// Twin round tactical headlights recessed into fenders
		for _, sx := range []float64{-1, 1} {
			hx := sx * (hoodHalfW + (lay.halfW*0.94-hoodHalfW)*0.52)
			hy := hoodTopY - 0.34
			ms.chassis.addCylinder(
				mcrgtVec3{hx, hy, z1 - 0.08},
				mcrgtVec3{hx, hy, z1 + 0.01},
				0.105, 0.105, 14, true, true,
			)
			headSub.addCylinder(
				mcrgtVec3{hx, hy, z1 - 0.01},
				mcrgtVec3{hx, hy, z1 + 0.022},
				0.085, 0.085, 14, false, true,
			)
		}

		// Roof hatch ring & radio whip antenna
		hatchZ := (z0 + hoodRearZ - 0.24) * 0.5
		ms.accent.addCylinder(
			mcrgtVec3{cabHalfW * 0.32, cabTopY, hatchZ},
			mcrgtVec3{cabHalfW * 0.32, cabTopY + 0.09, hatchZ},
			0.30, 0.30, 14, true, true,
		)
		antLen := rng.rangeF(0.75, 1.05)
		antLean := rng.rangeF(-0.08, 0.08)
		ms.chassis.addCylinder(
			mcrgtVec3{-cabHalfW * 0.80, cabTopY, z0 + 0.18},
			mcrgtVec3{-cabHalfW*0.80 + antLean, cabTopY + antLen, z0 + 0.10},
			0.012, 0.005, 6, true, true,
		)

		// West-Coast side mirrors
		mcrgtBuildSideMirrors(ms, cabHalfW, beltY+0.12, cabTopY-0.18, hoodRearZ-0.12, 0.22, 0.32, 0.14, false)
	}
}

func mcrgtBuildSideMirrors(ms *mcrgtMatSet, cabHalfW, yLow, yHigh, zPos, armOut, mirrorH, mirrorW float64, scifi bool) {
	midY := (yLow + yHigh) * 0.5
	for _, sx := range []float64{-1, 1} {
		xIn := sx * cabHalfW
		xOut := sx * (cabHalfW + armOut)
		// Upper & lower tubular arms
		ms.chrome.addCylinder(mcrgtVec3{xIn, yHigh, zPos}, mcrgtVec3{xOut, yHigh, zPos}, 0.014, 0.014, 6, true, true)
		ms.chrome.addCylinder(mcrgtVec3{xIn, yLow, zPos}, mcrgtVec3{xOut, yLow, zPos}, 0.014, 0.014, 6, true, true)
		// Mirror housing
		if scifi {
			ms.accent.addBox(xOut-mirrorW*0.5, midY-mirrorH*0.5, zPos-0.06, xOut+mirrorW*0.5, midY+mirrorH*0.5, zPos+0.06)
		} else {
			ms.chassis.addBox(xOut-mirrorW*0.5, midY-mirrorH*0.5, zPos-0.025, xOut+mirrorW*0.5, midY+mirrorH*0.5, zPos+0.025)
			// Reflective glass facing rear (-Z)
			ms.glass.addBox(xOut-mirrorW*0.42, midY-mirrorH*0.44, zPos-0.032, xOut+mirrorW*0.42, midY+mirrorH*0.44, zPos-0.022)
		}
	}
}

func mcrgtBuildCargoBody(ms *mcrgtMatSet, lay mcrgtLayout, cfg mcrgtConfig, rng *mcrgtRNG) {
	switch cfg.style {
	case "boxvan":
		mcrgtBuildBoxVanCargo(ms, lay, cfg, rng)
	case "scifi":
		mcrgtBuildSciFiCargo(ms, lay, cfg, rng)
	default:
		mcrgtBuildMilitaryCargo(ms, lay, cfg, rng)
	}
}

func mcrgtBuildMilitaryCargo(ms *mcrgtMatSet, lay mcrgtLayout, cfg mcrgtConfig, rng *mcrgtRNG) {
	bedW := lay.W * 0.96
	bedHalfW := bedW * 0.5
	z0 := lay.cargoRearZ
	z1 := lay.cargoFrontZ
	floorY := lay.bedFloorY
	sideH := (lay.H - floorY) * 0.34
	sideTopY := floorY + sideH
	canopyTopY := lay.H
	wallT := 0.06

	// Steel perimeter flatbed sub-frame
	ms.chassis.addBox(-bedHalfW, lay.chassisTopY, z0, bedHalfW, floorY, z1)

	// Individual wooden deck planks
	plankCount := 10
	plankW := (bedW - 0.12) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		px0 := -bedHalfW + 0.06 + float64(i)*plankW + 0.008
		px1 := px0 + plankW - 0.016
		ms.bed.addBox(px0, floorY, z0+0.04, px1, floorY+0.045, z1-0.04)
	}

	// Front headboard wall & left/right drop-side walls
	ms.paint.addBox(-bedHalfW, floorY, z1-wallT, bedHalfW, sideTopY, z1)
	for _, sx := range []float64{-1, 1} {
		x0 := sx * (bedHalfW - wallT)
		x1 := sx * bedHalfW
		ms.paint.addBox(x0, floorY, z0+wallT, x1, sideTopY, z1-wallT)
		// Exterior vertical stake ribs on drop-sides
		for i := 0; i < 6; i++ {
			rz := z0 + 0.14 + float64(i)*(z1-z0-0.28)/5.0
			ms.accent.addBox(sx*(bedHalfW-0.01), floorY, rz-0.03, sx*(bedHalfW+0.035), sideTopY, rz+0.03)
		}
		// Interior fold-down wooden troop benches
		benchX0 := sx * (bedHalfW - wallT - 0.34)
		benchX1 := sx * (bedHalfW - wallT - 0.02)
		ms.bed.addBox(benchX0, floorY+0.42, z0+0.25, benchX1, floorY+0.47, z1-0.25)
		for _, bz := range []float64{z0 + 0.45, (z0 + z1) * 0.5, z1 - 0.45} {
			ms.chassis.addBox(sx*(bedHalfW-wallT-0.30), floorY+0.04, bz-0.025, sx*(bedHalfW-wallT-0.24), floorY+0.42, bz+0.025)
		}
	}

	// Supply crate inside cargo bed (seed-varied position)
	crateZ := z0 + (z1-z0)*rng.rangeF(0.42, 0.65)
	crateW := bedW * 0.36
	ms.bed.addBox(-crateW*0.5, floorY+0.045, crateZ-0.38, crateW*0.5, floorY+0.56, crateZ+0.38)
	ms.accent.addBox(-crateW*0.52, floorY+0.12, crateZ-0.36, crateW*0.52, floorY+0.18, crateZ+0.36)

	// Arched steel canopy bows + draped canvas canopy with rib undulations
	bowCount := 6
	archSegs := 14
	archH := canopyTopY - sideTopY
	sagAmp := rng.rangeF(0.022, 0.042)

	bowPt := func(u, z float64, sag float64) mcrgtVec3 {
		// u in [0, 1] from -X side over arch to +X side
		// Vertical sides for first/last 25%, rounded arch across top 50%
		var x, y float64
		if u <= 0.25 {
			t := u / 0.25
			x = -bedHalfW
			y = sideTopY + t*(archH*0.58)
		} else if u >= 0.75 {
			t := (u - 0.75) / 0.25
			x = bedHalfW
			y = sideTopY + (1.0-t)*(archH*0.58)
		} else {
			t := (u - 0.25) / 0.50 // 0..1 across roof arch
			ang := math.Pi * (1.0 - t)
			x = bedHalfW * math.Cos(ang)
			y = sideTopY + archH*0.58 + archH*0.42*math.Sin(ang)
		}
		// Subtle inward sag between ribs
		if sag > 0 {
			y -= sag * math.Sin(u*math.Pi)
			if u < 0.25 {
				x += sag * 0.45 * math.Sin((u/0.25)*math.Pi)
			} else if u > 0.75 {
				x -= sag * 0.45 * math.Sin(((u-0.75)/0.25)*math.Pi)
			}
		}
		return mcrgtVec3{x, y, z}
	}

	// Steel structural bows
	for bi := 0; bi < bowCount; bi++ {
		bz := z0 + 0.05 + float64(bi)*(z1-z0-0.10)/float64(bowCount-1)
		for si := 0; si < archSegs; si++ {
			p0 := bowPt(float64(si)/float64(archSegs), bz, 0)
			p1 := bowPt(float64(si+1)/float64(archSegs), bz, 0)
			// Slightly inset inside canvas shell
			p0.x *= 0.96
			p1.x *= 0.96
			p0.y -= 0.025
			p1.y -= 0.025
			ms.chassis.addCylinder(p0, p1, 0.022, 0.022, 6, true, true)
		}
	}

	// Canvas canopy surface stretched across bows (2 subdivisions per bay for smooth rib sag)
	zSteps := (bowCount - 1) * 2
	for zi := 0; zi < zSteps; zi++ {
		t0 := float64(zi) / float64(zSteps)
		t1 := float64(zi+1) / float64(zSteps)
		za := z0 + 0.02 + t0*(z1-z0-0.04)
		zb := z0 + 0.02 + t1*(z1-z0-0.04)
		sag0 := 0.0
		if zi%2 == 1 {
			sag0 = sagAmp
		}
		sag1 := 0.0
		if (zi+1)%2 == 1 {
			sag1 = sagAmp
		}
		for si := 0; si < archSegs; si++ {
			u0 := float64(si) / float64(archSegs)
			u1 := float64(si+1) / float64(archSegs)
			a := bowPt(u0, za, sag0)
			b := bowPt(u0, zb, sag1)
			c := bowPt(u1, zb, sag1)
			d := bowPt(u1, za, sag0)
			// Outer face
			ms.cargo.addQuadFlat(a, b, c, d, t0, u0, t1, u1)
			// Inner face (slightly inset for solid thickness)
			ia := mcrgtVec3{a.x * 0.985, a.y - 0.015, a.z}
			ib := mcrgtVec3{b.x * 0.985, b.y - 0.015, b.z}
			ic := mcrgtVec3{c.x * 0.985, c.y - 0.015, c.z}
			id := mcrgtVec3{d.x * 0.985, d.y - 0.015, d.z}
			ms.cargo.addQuadFlat(ia, id, ic, ib, t0, u0, t1, u1)
		}
	}

	// Front canvas bulkhead closing the canopy behind the cab
	frontCenter := mcrgtVec3{0, sideTopY + archH*0.35, z1 - 0.02}
	for si := 0; si < archSegs; si++ {
		p0 := bowPt(float64(si)/float64(archSegs), z1-0.02, 0)
		p1 := bowPt(float64(si+1)/float64(archSegs), z1-0.02, 0)
		ms.cargo.addTriFlat(frontCenter, p1, p0, 0.5, 0.5, 1, 1, 0, 1)
	}

	// Rolled rear canvas header flap at top of rear arch
	ms.cargo.addCylinder(
		mcrgtVec3{-bedHalfW * 0.92, sideTopY + archH*0.84, z0 + 0.02},
		mcrgtVec3{bedHalfW * 0.92, sideTopY + archH*0.84, z0 + 0.02},
		0.085, 0.085, 10, true, true,
	)

	// Hinged rear tailgate (pivots around bottom edge y=floorY, z=z0)
	hingePivot := mcrgtVec3{0, floorY, z0 + wallT*0.5}
	tailAngle := 0.0
	if cfg.open {
		tailAngle = -105.0 * math.Pi / 180.0
	}
	xf := func(p mcrgtVec3) mcrgtVec3 {
		return mcrgtRotX(p, hingePivot, tailAngle)
	}
	ms.paint.addBoxXform(-bedHalfW+wallT, floorY, z0, bedHalfW-wallT, sideTopY, z0+wallT, xf)
	// Tailgate reinforcing ribs & chrome latches
	for _, rx := range []float64{-0.75, -0.25, 0.25, 0.75} {
		x := rx * (bedHalfW - wallT)
		ms.accent.addBoxXform(x-0.03, floorY+0.04, z0-0.025, x+0.03, sideTopY-0.04, z0+0.01, xf)
	}
	for _, sx := range []float64{-1, 1} {
		hx := sx * (bedHalfW - 0.16)
		ms.chrome.addBoxXform(hx-0.035, floorY-0.02, z0-0.025, hx+0.035, floorY+0.06, z0+0.02, xf)
	}
}

func mcrgtBuildBoxVanCargo(ms *mcrgtMatSet, lay mcrgtLayout, cfg mcrgtConfig, rng *mcrgtRNG) {
	boxW := lay.W * 0.98
	boxHalfW := boxW * 0.5
	z0 := lay.cargoRearZ
	z1 := lay.cargoFrontZ
	floorY := lay.bedFloorY
	roofY := lay.H
	wallT := 0.065

	// Sub-frame and interior cargo deck floor
	ms.chassis.addBox(-boxHalfW, lay.chassisTopY, z0, boxHalfW, floorY, z1)
	ms.bed.addBox(-boxHalfW+wallT, floorY, z0+wallT, boxHalfW-wallT, floorY+0.045, z1-wallT)

	// Hollow cargo box: front wall, roof, left wall, right wall
	ms.cargo.addBox(-boxHalfW, floorY, z1-wallT, boxHalfW, roofY, z1)
	ms.cargo.addBox(-boxHalfW, roofY-wallT, z0, boxHalfW, roofY, z1)
	for _, sx := range []float64{-1, 1} {
		x0 := sx * (boxHalfW - wallT)
		x1 := sx * boxHalfW
		ms.cargo.addBox(x0, floorY, z0, x1, roofY, z1)

		// Exterior corrugated vertical stiffening ribs
		ribCount := 12
		for i := 0; i < ribCount; i++ {
			rz := z0 + 0.16 + float64(i)*(z1-z0-0.32)/float64(ribCount-1)
			ms.cargo.addBox(sx*(boxHalfW-0.005), floorY+0.08, rz-0.022, sx*(boxHalfW+0.024), roofY-0.08, rz+0.022)
		}

		// Side livery stripe along cargo box
		stripeY0 := floorY + (roofY-floorY)*0.34
		stripeY1 := floorY + (roofY-floorY)*0.48
		ms.accent.addBox(sx*(boxHalfW+0.015), stripeY0, z0+0.10, sx*(boxHalfW+0.032), stripeY1, z1-0.10)
	}

	// Corner aluminum extrusions & roof perimeter rail
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{z0, z1} {
			ms.chrome.addBox(sx*(boxHalfW-0.03), floorY, sz-0.04, sx*(boxHalfW+0.03), roofY+0.01, sz+0.04)
		}
		ms.chrome.addBox(sx*(boxHalfW-0.03), roofY-0.04, z0, sx*(boxHalfW+0.03), roofY+0.025, z1)
	}

	// Upper rear clearance marker lights
	tailSub := ms.taillight(cfg.lit)
	for _, fx := range []float64{-0.85, -0.18, 0.0, 0.18, 0.85} {
		cx := fx * boxHalfW
		tailSub.addBox(cx-0.04, roofY-0.07, z0-0.025, cx+0.04, roofY-0.01, z0+0.005)
	}

	// Interior cargo pallet/boxes (visible when rear doors open)
	palletZ := z0 + (z1-z0)*rng.rangeF(0.35, 0.60)
	ms.bed.addBox(-boxHalfW*0.55, floorY+0.045, palletZ-0.45, boxHalfW*0.55, floorY+0.16, palletZ+0.45)
	ms.accent.addBox(-boxHalfW*0.48, floorY+0.16, palletZ-0.40, boxHalfW*0.48, floorY+0.92, palletZ+0.40)

	// Twin vertical hinged rear swing cargo doors
	doorH0 := floorY + 0.02
	doorH1 := roofY - wallT
	doorGap := 0.015
	for _, sx := range []float64{-1, 1} {
		hinge := mcrgtVec3{sx * (boxHalfW - wallT*0.5), 0, z0 + wallT*0.5}
		angle := 0.0
		if cfg.open {
			// Swing outward around vertical hinge: +X door opens by -125 deg, -X door by +125 deg
			angle = -sx * 125.0 * math.Pi / 180.0
		}
		xf := func(p mcrgtVec3) mcrgtVec3 {
			return mcrgtRotY(p, hinge, angle)
		}

		var dx0, dx1 float64
		if sx < 0 {
			dx0 = -(boxHalfW - wallT)
			dx1 = -doorGap
		} else {
			dx0 = doorGap
			dx1 = boxHalfW - wallT
		}
		ms.cargo.addBoxXform(dx0, doorH0, z0, dx1, doorH1, z0+wallT, xf)

		// Vertical chrome cam-lock bar & handle on each door leaf
		barX := sx * (boxHalfW * 0.28)
		ms.chrome.addBoxXform(barX-0.02, doorH0+0.08, z0-0.035, barX+0.02, doorH1-0.08, z0+0.005, xf)
		ms.chrome.addBoxXform(barX-0.02, doorH0+0.55, z0-0.06, barX+sx*0.18, doorH0+0.62, z0-0.02, xf)

		// 3 exterior hinge brackets along the vertical pivot edge
		for _, hy := range []float64{doorH0 + 0.22, (doorH0 + doorH1) * 0.5, doorH1 - 0.22} {
			hx := sx * (boxHalfW - wallT)
			ms.chrome.addBoxXform(hx-0.04, hy-0.04, z0-0.03, hx+0.04, hy+0.04, z0+0.03, xf)
		}
	}
}

func mcrgtBuildSciFiCargo(ms *mcrgtMatSet, lay mcrgtLayout, cfg mcrgtConfig, rng *mcrgtRNG) {
	boxW := lay.W * 0.98
	boxHalfW := boxW * 0.5
	z0 := lay.cargoRearZ
	z1 := lay.cargoFrontZ
	floorY := lay.bedFloorY
	roofY := lay.H
	shoulderY := floorY + (roofY-floorY)*0.72
	topHalfW := boxHalfW * 0.80
	wallT := 0.08

	// Sub-frame and metallic cargo deck
	ms.chassis.addBox(-boxHalfW*0.92, lay.chassisTopY, z0, boxHalfW*0.92, floorY, z1)
	ms.bed.addBox(-boxHalfW+wallT, floorY, z0+wallT, boxHalfW-wallT, floorY+0.06, z1-wallT)

	// Front armored bulkhead
	ms.cargo.addBox(-boxHalfW, floorY, z1-wallT, boxHalfW, shoulderY, z1)
	ms.cargo.addBox(-topHalfW, shoulderY, z1-wallT, topHalfW, roofY, z1)

	// Roof armor deck
	ms.cargo.addBox(-topHalfW, roofY-wallT, z0, topHalfW, roofY, z1)

	// Left and right lower vertical armor walls + sloped upper shoulder facets
	for _, sx := range []float64{-1, 1} {
		// Lower side wall
		ms.cargo.addBox(sx*(boxHalfW-wallT), floorY, z0, sx*boxHalfW, shoulderY, z1)
		// Sloped shoulder plate (quad strip outer + inner)
		p0 := mcrgtVec3{sx * boxHalfW, shoulderY, z0}
		p1 := mcrgtVec3{sx * boxHalfW, shoulderY, z1}
		p2 := mcrgtVec3{sx * topHalfW, roofY, z1}
		p3 := mcrgtVec3{sx * topHalfW, roofY, z0}
		if sx > 0 {
			ms.cargo.addQuadFlat(p1, p0, p3, p2, 0, 0, z1-z0, 1)
		} else {
			ms.cargo.addQuadFlat(p0, p1, p2, p3, 0, 0, z1-z0, 1)
		}

		// Heavy external structural armor ribs
		ribCount := 6
		for i := 0; i < ribCount; i++ {
			rz := z0 + 0.22 + float64(i)*(z1-z0-0.44)/float64(ribCount-1)
			ms.accent.addBox(sx*(boxHalfW-0.01), floorY+0.04, rz-0.06, sx*(boxHalfW+0.055), shoulderY, rz+0.06)
		}

		// Side cooling louver bank & illuminated status bar
		louverZ0 := z0 + (z1-z0)*0.22
		louverZ1 := z0 + (z1-z0)*0.78
		ms.chassis.addBox(sx*(boxHalfW+0.005), floorY+0.32, louverZ0, sx*(boxHalfW+0.04), floorY+0.68, louverZ1)
		ms.headlight(cfg.lit).addBox(sx*(boxHalfW+0.02), shoulderY-0.12, louverZ0+0.15, sx*(boxHalfW+0.045), shoulderY-0.06, louverZ1-0.15)
	}

	// Roof tie-down cargo rails & comms fin
	for _, sx := range []float64{-1, 1} {
		rx := sx * topHalfW * 0.85
		ms.chassis.addCylinder(mcrgtVec3{rx, roofY + 0.08, z0 + 0.25}, mcrgtVec3{rx, roofY + 0.08, z1 - 0.25}, 0.025, 0.025, 8, true, true)
		for _, pz := range []float64{z0 + 0.30, (z0 + z1) * 0.5, z1 - 0.30} {
			ms.chassis.addBox(rx-0.03, roofY, pz-0.03, rx+0.03, roofY+0.09, pz+0.03)
		}
	}

	// Interior armored cargo canister (seed-varied)
	canZ := z0 + (z1-z0)*rng.rangeF(0.38, 0.62)
	ms.accent.addBox(-topHalfW*0.58, floorY+0.06, canZ-0.55, topHalfW*0.58, floorY+0.88, canZ+0.55)
	ms.headlight(cfg.lit).addBox(-topHalfW*0.42, floorY+0.78, canZ-0.56, topHalfW*0.42, floorY+0.83, canZ-0.54)

	// Powered rear hydraulic ramp door (pivots around bottom edge y=floorY, z=z0)
	hinge := mcrgtVec3{0, floorY, z0 + wallT*0.5}
	rampAngle := 0.0
	if cfg.open {
		rampAngle = -112.0 * math.Pi / 180.0
	}
	xf := func(p mcrgtVec3) mcrgtVec3 {
		return mcrgtRotX(p, hinge, rampAngle)
	}
	ms.cargo.addBoxXform(-topHalfW+0.04, floorY, z0, topHalfW-0.04, roofY-wallT, z0+wallT, xf)
	// Ramp tread bars on interior surface + exterior armor chevron plate
	for i := 0; i < 6; i++ {
		ry := floorY + 0.16 + float64(i)*(roofY-wallT-floorY-0.32)/5.0
		ms.chassis.addBoxXform(-topHalfW+0.12, ry-0.025, z0+wallT-0.01, topHalfW-0.12, ry+0.025, z0+wallT+0.035, xf)
	}
	ms.accent.addBoxXform(-topHalfW*0.65, floorY+0.25, z0-0.035, topHalfW*0.65, roofY-0.32, z0+0.005, xf)

	// Twin hydraulic actuator pistons connecting rear frame to ramp
	for _, sx := range []float64{-1, 1} {
		px := sx * (topHalfW - 0.06)
		pAnchor := mcrgtVec3{px, shoulderY - 0.12, z0 + 0.18}
		pRamp := xf(mcrgtVec3{px, floorY + (roofY-floorY)*0.55, z0 + wallT})
		ms.chrome.addCylinder(pAnchor, pRamp, 0.032, 0.024, 8, true, true)
	}
}

func mcrgtBuild(opts mcrgtOptions) (*scenemodel.Built, mcrgtReport, error) {
	cfg, err := mcrgtResolveConfig(opts)
	if err != nil {
		return nil, mcrgtReport{}, err
	}

	rng := mcrgtNewRNG(cfg.seed)
	lay := mcrgtComputeLayout(cfg)
	ms := mcrgtNewMatSet()

	mcrgtBuildChassisAndUndercarriage(ms, lay, cfg, rng)
	mcrgtBuildCab(ms, lay, cfg, rng)
	mcrgtBuildCargoBody(ms, lay, cfg, rng)

	// Ground mesh cleanly on y = 0 (handles tread lug protrusion below wheelR).
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sub := range ms.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := mcrgtGetPalette(cfg.style, cfg.material, rng)

	type mcrgtMatDef struct {
		sub      *mcrgtSubmesh
		mat      scenemodel.Material
		emissive bool
	}
	matDefs := []mcrgtMatDef{
		{
			sub: ms.paint,
			mat: scenemodel.Material{
				Name:      "cargotruck_paint",
				BaseColor: pal.paintColor,
				Roughness: pal.paintRough,
				Metallic:  pal.paintMetal,
			},
		},
		{
			sub: ms.accent,
			mat: scenemodel.Material{
				Name:      "cargotruck_accent",
				BaseColor: pal.accentColor,
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
			},
		},
		{
			sub: ms.chassis,
			mat: scenemodel.Material{
				Name:      "cargotruck_chassis",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.16, W: 1},
				Roughness: 0.56,
				Metallic:  0.72,
			},
		},
		{
			sub: ms.chrome,
			mat: scenemodel.Material{
				Name:      "cargotruck_chrome",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1},
				Roughness: 0.20,
				Metallic:  0.92,
			},
		},
		{
			sub: ms.rubber,
			mat: scenemodel.Material{
				Name:      "cargotruck_rubber",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1},
				Roughness: 0.88,
				Metallic:  0.04,
			},
		},
		{
			sub: ms.cargo,
			mat: scenemodel.Material{
				Name:      "cargotruck_cargo",
				BaseColor: pal.cargoColor,
				Roughness: pal.cargoRough,
				Metallic:  pal.cargoMetal,
			},
		},
		{
			sub: ms.bed,
			mat: scenemodel.Material{
				Name:      "cargotruck_bed",
				BaseColor: pal.bedColor,
				Roughness: pal.bedRough,
				Metallic:  pal.bedMetal,
			},
		},
		{
			sub: ms.glass,
			mat: scenemodel.Material{
				Name:      "cargotruck_glass",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.19, Z: 0.24, W: 1},
				Roughness: 0.08,
				Metallic:  0.18,
			},
		},
		{
			sub: ms.headlightLit,
			mat: scenemodel.Material{
				Name:      "cargotruck_headlight_emissive",
				BaseColor: pal.headBase,
				Emissive:  pal.headEmit,
				Roughness: 0.14,
				Metallic:  0.05,
			},
			emissive: true,
		},
		{
			sub: ms.headlightUnlit,
			mat: scenemodel.Material{
				Name:      "cargotruck_headlight_unlit",
				BaseColor: math3d.Vec4{X: 0.58, Y: 0.62, Z: 0.64, W: 1},
				Roughness: 0.22,
				Metallic:  0.12,
			},
		},
		{
			sub: ms.taillightLit,
			mat: scenemodel.Material{
				Name:      "cargotruck_taillight_emissive",
				BaseColor: pal.tailBase,
				Emissive:  pal.tailEmit,
				Roughness: 0.16,
				Metallic:  0.05,
			},
			emissive: true,
		},
		{
			sub: ms.taillightUnlit,
			mat: scenemodel.Material{
				Name:      "cargotruck_taillight_unlit",
				BaseColor: math3d.Vec4{X: 0.34, Y: 0.08, Z: 0.06, W: 1},
				Roughness: 0.26,
				Metallic:  0.10,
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
	node := scene3d.NewNode("cargotruck")
	if err := root.AddChild(node); err != nil {
		return nil, mcrgtReport{}, fmt.Errorf("gen mesh cargotruck: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cargotruck": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cargotruck",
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

	rep := mcrgtReport{
		Style:       cfg.style,
		Material:    cfg.material,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		Axles:       cfg.axles,
		Wheels:      cfg.axles * 2,
		Open:        cfg.open,
		Lit:         cfg.lit,
		HasEmissive: hasEmissive,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mcrgtCleanVec3(bMin),
		BoundsMax:   mcrgtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcrgtCleanVec3(v [3]float64) [3]float64 {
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

func mcrgtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mcrgt-*.tmp")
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

func mcrgtWriteGLB(outPath string, opts mcrgtOptions) (mcrgtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcrgtReport{}, errors.New("gen mesh cargotruck: output path is required")
	}

	built, rep, err := mcrgtBuild(opts)
	if err != nil {
		return mcrgtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcrgtReport{}, fmt.Errorf("gen mesh cargotruck: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcrgtReport{}, fmt.Errorf("gen mesh cargotruck: mkdir: %w", err)
	}
	if err := mcrgtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcrgtReport{}, fmt.Errorf("gen mesh cargotruck: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
