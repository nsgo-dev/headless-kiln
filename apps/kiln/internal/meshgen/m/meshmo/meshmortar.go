package meshmo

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

var MeshmortarCommand = &clikit.Command{
	Name:    "meshmortar",
	Summary: "Generate procedural tactical infantry, medieval siege bombard, and sci-fi plasma mortar GLBs (infantry, siege, plasma)",
	Define:  mmrtrDefine,
}

const (
	mmrtrDefaultStyle = "infantry"
	mmrtrDefaultElev  = 60.0
	mmrtrDefaultAmmo  = true
	mmrtrDefaultLit   = true
	mmrtrDefaultSeed  = int64(1)
)

type mmrtrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Elev   float64
	Ammo   bool
	Lit    bool
	Seed   int64
}

type mmrtrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Elev      float64    `json:"elev"`
	Ammo      bool       `json:"ammo"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Materials int        `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	MinY      float64    `json:"minY"`
	MaxY      float64    `json:"maxY"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmrtrResult struct {
	clikit.Result
	mmrtrReport
}

func mmrtrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		elev    float64
		ammo    bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmrtrDefaultStyle, "mortar `style`: infantry, siege, or plasma")
	fs.Float64Var(&width, "width", 0, "footprint `width` in meters (0 uses style default; 0.4..6)")
	fs.Float64Var(&depth, "depth", 0, "footprint `depth` in meters (0 uses style default; 0.4..6)")
	fs.Float64Var(&height, "height", 0, "barrel assembly `height` in meters (0 uses style default; 0.5..5)")
	fs.Float64Var(&elev, "elev", mmrtrDefaultElev, "high-angle mortar barrel `elevation` in degrees (40..80)")
	fs.BoolVar(&ammo, "ammo", mmrtrDefaultAmmo, "include stacked ammunition (finned mortar shells in crate, iron/stone bombs, or energy canisters)")
	fs.BoolVar(&lit, "lit", mmrtrDefaultLit, "enable glowing plasma coils, targeting optics, or slow-match brazier ember")
	fs.Int64Var(&seed, "seed", mmrtrDefaultSeed, "deterministic PRNG `seed` for shell, crate, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mortar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mortar needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mmrtrValidStyle(style) {
			return clikit.Usagef("-style must be infantry, siege, or plasma, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < 0.4 || width > 6.0)) {
			return clikit.Usagef("-width must be 0 or in [0.4, 6], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || (depth != 0 && (depth < 0.4 || depth > 6.0)) {
			return clikit.Usagef("-depth must be 0 or in [0.4, 6], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < 0.5 || height > 5.0)) {
			return clikit.Usagef("-height must be 0 or in [0.5, 5], got %v", height)
		}
		if math.IsNaN(elev) || math.IsInf(elev, 0) || elev < 40.0 || elev > 80.0 {
			return clikit.Usagef("-elev must be in [40, 80], got %v", elev)
		}

		opts := mmrtrOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Elev:   elev,
			Ammo:   ammo,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mmrtrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmrtrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshmortar"},
			mmrtrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, dims=%.2fx%.2fx%.2fm, elev=%.1fdeg, ammo=%t, lit=%t, mats=%d, verts=%d, tris=%d, y=[%.3g..%.3g])\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Elev, rep.Ammo, rep.Lit,
				rep.Materials, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmrtrValidStyle(s string) bool {
	switch s {
	case "infantry", "siege", "plasma":
		return true
	default:
		return false
	}
}

func mmrtrDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "siege":
		return 1.80, 2.10, 1.45
	case "plasma":
		return 1.75, 1.90, 1.60
	default: // infantry (81mm tactical mortar)
		return 1.45, 1.55, 1.35
	}
}

func mmrtrResolveDims(opts mmrtrOptions) (w, d, h float64) {
	w, d, h = mmrtrDefaultDims(opts.Style)
	if opts.Width > 0 {
		w = opts.Width
	}
	if opts.Depth > 0 {
		d = opts.Depth
	}
	if opts.Height > 0 {
		h = opts.Height
	}
	return w, d, h
}

// mmrtrRNG is a deterministic xorshift64* PRNG.
type mmrtrRNG struct {
	state uint64
}

func mmrtrNewRNG(seed int64) *mmrtrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mmrtrRNG{state: s}
}

func (r *mmrtrRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mmrtrRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mmrtrRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mmrtrSubmesh accumulates triangle geometry for a single material slot.
type mmrtrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mmrtrVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mmrtrVec2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mmrtrAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mmrtrSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mmrtrScale(a math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: a.X * f, Y: a.Y * f, Z: a.Z * f}
}

func mmrtrDot(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

func mmrtrCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mmrtrLen(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mmrtrNormalize(v math3d.Vec3) math3d.Vec3 {
	l := mmrtrLen(v)
	if l < 1e-9 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

// mmrtrOrthoBasis builds right-handed orthonormal basis (u, v) perpendicular to unit axis w.
func mmrtrOrthoBasis(w math3d.Vec3) (u, v math3d.Vec3) {
	ref := mmrtrVec3(1, 0, 0)
	if math.Abs(mmrtrDot(w, ref)) > 0.9 {
		ref = mmrtrVec3(0, 0, 1)
	}
	u = mmrtrNormalize(mmrtrCross(ref, w))
	v = mmrtrNormalize(mmrtrCross(w, u))
	return u, v
}

func (m *mmrtrSubmesh) addTri(p0, p1, p2, n math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2)
	m.normals = append(m.normals, n, n, n)
	m.uvs = append(m.uvs, uv0, uv1, uv2)
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mmrtrSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2, p3)
	m.normals = append(m.normals, n, n, n, n)
	m.uvs = append(m.uvs, uv0, uv1, uv2, uv3)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mmrtrSubmesh) addQuadAuto(p0, p1, p2, p3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	n := mmrtrNormalize(mmrtrCross(mmrtrSub(p1, p0), mmrtrSub(p2, p0)))
	m.addQuad(p0, p1, p2, p3, n, uv0, uv1, uv2, uv3)
}

// mmrtrAddBox adds an axis-aligned box spanning [x0..x1], [y0..y1], [z0..z1].
func mmrtrAddBox(m *mmrtrSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-6 || dy < 1e-6 || dz < 1e-6 {
		return
	}
	p000 := mmrtrVec3(x0, y0, z0)
	p100 := mmrtrVec3(x1, y0, z0)
	p110 := mmrtrVec3(x1, y1, z0)
	p010 := mmrtrVec3(x0, y1, z0)
	p001 := mmrtrVec3(x0, y0, z1)
	p101 := mmrtrVec3(x1, y0, z1)
	p111 := mmrtrVec3(x1, y1, z1)
	p011 := mmrtrVec3(x0, y1, z1)

	// +Z front
	m.addQuad(p001, p101, p111, p011, mmrtrVec3(0, 0, 1),
		mmrtrVec2(0, 0), mmrtrVec2(dx, 0), mmrtrVec2(dx, dy), mmrtrVec2(0, dy))
	// -Z back
	m.addQuad(p100, p000, p010, p110, mmrtrVec3(0, 0, -1),
		mmrtrVec2(0, 0), mmrtrVec2(dx, 0), mmrtrVec2(dx, dy), mmrtrVec2(0, dy))
	// +X right
	m.addQuad(p101, p100, p110, p111, mmrtrVec3(1, 0, 0),
		mmrtrVec2(0, 0), mmrtrVec2(dz, 0), mmrtrVec2(dz, dy), mmrtrVec2(0, dy))
	// -X left
	m.addQuad(p000, p001, p011, p010, mmrtrVec3(-1, 0, 0),
		mmrtrVec2(0, 0), mmrtrVec2(dz, 0), mmrtrVec2(dz, dy), mmrtrVec2(0, dy))
	// +Y top
	m.addQuad(p011, p111, p110, p010, mmrtrVec3(0, 1, 0),
		mmrtrVec2(0, 0), mmrtrVec2(dx, 0), mmrtrVec2(dx, dz), mmrtrVec2(0, dz))
	// -Y bottom
	m.addQuad(p000, p100, p101, p001, mmrtrVec3(0, -1, 0),
		mmrtrVec2(0, 0), mmrtrVec2(dx, 0), mmrtrVec2(dx, dz), mmrtrVec2(0, dz))
}

// mmrtrAddOrientedBox adds a box centered at center with orthonormal basis (axX, axY, axZ) and half-extents (hx, hy, hz).
func mmrtrAddOrientedBox(m *mmrtrSubmesh, center, axX, axY, axZ math3d.Vec3, hx, hy, hz float64) {
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	ex := mmrtrScale(axX, hx)
	ey := mmrtrScale(axY, hy)
	ez := mmrtrScale(axZ, hz)

	pt := func(sx, sy, sz float64) math3d.Vec3 {
		return mmrtrAdd(center, mmrtrAdd(mmrtrScale(ex, sx), mmrtrAdd(mmrtrScale(ey, sy), mmrtrScale(ez, sz))))
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	dx, dy, dz := 2*hx, 2*hy, 2*hz
	nxPos := mmrtrNormalize(axX)
	nxNeg := mmrtrScale(nxPos, -1)
	nyPos := mmrtrNormalize(axY)
	nyNeg := mmrtrScale(nyPos, -1)
	nzPos := mmrtrNormalize(axZ)
	nzNeg := mmrtrScale(nzPos, -1)

	m.addQuad(p001, p101, p111, p011, nzPos, mmrtrVec2(0, 0), mmrtrVec2(dx, 0), mmrtrVec2(dx, dy), mmrtrVec2(0, dy))
	m.addQuad(p100, p000, p010, p110, nzNeg, mmrtrVec2(0, 0), mmrtrVec2(dx, 0), mmrtrVec2(dx, dy), mmrtrVec2(0, dy))
	m.addQuad(p101, p100, p110, p111, nxPos, mmrtrVec2(0, 0), mmrtrVec2(dz, 0), mmrtrVec2(dz, dy), mmrtrVec2(0, dy))
	m.addQuad(p000, p001, p011, p010, nxNeg, mmrtrVec2(0, 0), mmrtrVec2(dz, 0), mmrtrVec2(dz, dy), mmrtrVec2(0, dy))
	m.addQuad(p011, p111, p110, p010, nyPos, mmrtrVec2(0, 0), mmrtrVec2(dx, 0), mmrtrVec2(dx, dz), mmrtrVec2(0, dz))
	m.addQuad(p000, p100, p101, p001, nyNeg, mmrtrVec2(0, 0), mmrtrVec2(dx, 0), mmrtrVec2(dx, dz), mmrtrVec2(0, dz))
}

// mmrtrAddCylinder adds a tapered cylinder from p0 (radius r0) to p1 (radius r1).
func mmrtrAddCylinder(m *mmrtrSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mmrtrSub(p1, p0)
	length := mmrtrLen(axis)
	if length < 1e-6 || (r0 < 1e-6 && r1 < 1e-6) {
		return
	}
	w := mmrtrNormalize(axis)
	u, v := mmrtrOrthoBasis(w)
	slope := (r0 - r1) / length

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mmrtrAdd(mmrtrScale(u, ca), mmrtrScale(v, sa))
		n := mmrtrNormalize(mmrtrAdd(radial, mmrtrScale(w, slope)))

		v0 := mmrtrAdd(p0, mmrtrScale(radial, r0))
		v1 := mmrtrAdd(p1, mmrtrScale(radial, r1))

		m.positions = append(m.positions, v0, v1)
		m.normals = append(m.normals, n, n)
		m.uvs = append(m.uvs, mmrtrVec2(frac, 0), mmrtrVec2(frac, length))
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mmrtrScale(w, -1)
		cIdx := uint32(len(m.positions))
		m.positions = append(m.positions, p0)
		m.normals = append(m.normals, n0)
		m.uvs = append(m.uvs, mmrtrVec2(0.5, 0.5))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mmrtrAdd(mmrtrScale(u, ca), mmrtrScale(v, sa))
			m.positions = append(m.positions, mmrtrAdd(p0, mmrtrScale(radial, r0)))
			m.normals = append(m.normals, n0)
			m.uvs = append(m.uvs, mmrtrVec2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, cIdx+1+uint32(i+1), cIdx+1+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := uint32(len(m.positions))
		m.positions = append(m.positions, p1)
		m.normals = append(m.normals, w)
		m.uvs = append(m.uvs, mmrtrVec2(0.5, 0.5))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mmrtrAdd(mmrtrScale(u, ca), mmrtrScale(v, sa))
			m.positions = append(m.positions, mmrtrAdd(p1, mmrtrScale(radial, r1)))
			m.normals = append(m.normals, w)
			m.uvs = append(m.uvs, mmrtrVec2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(i+1))
		}
	}
}

// mmrtrAddHollowTube adds a thick-walled mortar tube from p0 to p1 with outer radius rOut, inner bore radius rIn, closed breech at p0, and open muzzle lip at p1.
func mmrtrAddHollowTube(m *mmrtrSubmesh, p0, p1 math3d.Vec3, rOut0, rOut1, rIn float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	axis := mmrtrSub(p1, p0)
	length := mmrtrLen(axis)
	if length < 1e-6 || rOut0 <= rIn || rOut1 <= rIn {
		return
	}
	w := mmrtrNormalize(axis)
	u, v := mmrtrOrthoBasis(w)

	// Outer wall + breech cap at p0.
	mmrtrAddCylinder(m, p0, p1, rOut0, rOut1, segs, true, false)

	// Inner bore wall (normals facing inward), starting slightly ahead of breech floor.
	boreStart := mmrtrAdd(p0, mmrtrScale(w, length*0.12))
	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mmrtrAdd(mmrtrScale(u, ca), mmrtrScale(v, sa))
		nIn := mmrtrScale(radial, -1)

		v0 := mmrtrAdd(boreStart, mmrtrScale(radial, rIn))
		v1 := mmrtrAdd(p1, mmrtrScale(radial, rIn))
		m.positions = append(m.positions, v0, v1)
		m.normals = append(m.normals, nIn, nIn)
		m.uvs = append(m.uvs, mmrtrVec2(frac, 0), mmrtrVec2(frac, length*0.88))
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i3, i2, i0, i1, i3)
	}

	// Bore floor cap facing +w.
	cIdx := uint32(len(m.positions))
	m.positions = append(m.positions, boreStart)
	m.normals = append(m.normals, w)
	m.uvs = append(m.uvs, mmrtrVec2(0.5, 0.5))
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mmrtrAdd(mmrtrScale(u, ca), mmrtrScale(v, sa))
		m.positions = append(m.positions, mmrtrAdd(boreStart, mmrtrScale(radial, rIn)))
		m.normals = append(m.normals, w)
		m.uvs = append(m.uvs, mmrtrVec2(0.5+0.5*ca, 0.5+0.5*sa))
	}
	for i := 0; i < segs; i++ {
		m.indices = append(m.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(i+1))
	}

	// Muzzle annular rim cap facing +w.
	rimBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mmrtrAdd(mmrtrScale(u, ca), mmrtrScale(v, sa))
		m.positions = append(m.positions,
			mmrtrAdd(p1, mmrtrScale(radial, rIn)),
			mmrtrAdd(p1, mmrtrScale(radial, rOut1)),
		)
		m.normals = append(m.normals, w, w)
		m.uvs = append(m.uvs, mmrtrVec2(frac, 0), mmrtrVec2(frac, 1))
	}
	for i := 0; i < segs; i++ {
		i0 := rimBase + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i1, i3, i0, i3, i2)
	}
}

type mmrtrProfilePt struct {
	t float64 // distance along axis
	r float64 // radius
}

// mmrtrAddLathe revolves a profile (t, r) around axis starting at origin.
func mmrtrAddLathe(m *mmrtrSubmesh, origin, axis math3d.Vec3, pts []mmrtrProfilePt, segs int, capStart, capEnd bool) {
	if len(pts) < 2 || segs < 3 {
		return
	}
	w := mmrtrNormalize(axis)
	u, v := mmrtrOrthoBasis(w)

	for s := 0; s < len(pts)-1; s++ {
		pA := pts[s]
		pB := pts[s+1]
		dt := pB.t - pA.t
		dr := pB.r - pA.r
		segLen := math.Hypot(dt, dr)
		if segLen < 1e-6 {
			continue
		}
		if pA.r < 1e-6 && pB.r < 1e-6 {
			continue
		}
		// Outward normal in (radial, axial) coordinates: (dt/segLen, -dr/segLen)
		nr := dt / segLen
		nw := -dr / segLen

		cA := mmrtrAdd(origin, mmrtrScale(w, pA.t))
		cB := mmrtrAdd(origin, mmrtrScale(w, pB.t))
		base := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			frac := float64(i) / float64(segs)
			ang := frac * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mmrtrAdd(mmrtrScale(u, ca), mmrtrScale(v, sa))
			n := mmrtrNormalize(mmrtrAdd(mmrtrScale(radial, nr), mmrtrScale(w, nw)))

			vA := mmrtrAdd(cA, mmrtrScale(radial, pA.r))
			vB := mmrtrAdd(cB, mmrtrScale(radial, pB.r))
			m.positions = append(m.positions, vA, vB)
			m.normals = append(m.normals, n, n)
			m.uvs = append(m.uvs, mmrtrVec2(frac, pA.t), mmrtrVec2(frac, pB.t))
		}
		for i := 0; i < segs; i++ {
			i0 := base + uint32(i*2)
			i1 := i0 + 1
			i2 := i0 + 2
			i3 := i0 + 3
			m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
		}
	}

	if capStart && pts[0].r > 1e-6 {
		c0 := mmrtrAdd(origin, mmrtrScale(w, pts[0].t))
		n0 := mmrtrScale(w, -1)
		cIdx := uint32(len(m.positions))
		m.positions = append(m.positions, c0)
		m.normals = append(m.normals, n0)
		m.uvs = append(m.uvs, mmrtrVec2(0.5, 0.5))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mmrtrAdd(mmrtrScale(u, ca), mmrtrScale(v, sa))
			m.positions = append(m.positions, mmrtrAdd(c0, mmrtrScale(radial, pts[0].r)))
			m.normals = append(m.normals, n0)
			m.uvs = append(m.uvs, mmrtrVec2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, cIdx+1+uint32(i+1), cIdx+1+uint32(i))
		}
	}

	last := pts[len(pts)-1]
	if capEnd && last.r > 1e-6 {
		c1 := mmrtrAdd(origin, mmrtrScale(w, last.t))
		cIdx := uint32(len(m.positions))
		m.positions = append(m.positions, c1)
		m.normals = append(m.normals, w)
		m.uvs = append(m.uvs, mmrtrVec2(0.5, 0.5))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mmrtrAdd(mmrtrScale(u, ca), mmrtrScale(v, sa))
			m.positions = append(m.positions, mmrtrAdd(c1, mmrtrScale(radial, last.r)))
			m.normals = append(m.normals, w)
			m.uvs = append(m.uvs, mmrtrVec2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(i+1))
		}
	}
}

// mmrtrAddTorus adds a torus centered at center whose ring lies in the plane perpendicular to axis.
func mmrtrAddTorus(m *mmrtrSubmesh, center, axis math3d.Vec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	if majorR < 1e-6 || minorR < 1e-6 {
		return
	}
	w := mmrtrNormalize(axis)
	u, v := mmrtrOrthoBasis(w)

	base := uint32(len(m.positions))
	for i := 0; i <= majorSegs; i++ {
		uf := float64(i) / float64(majorSegs)
		theta := uf * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := mmrtrAdd(mmrtrScale(u, ct), mmrtrScale(v, st))
		ringCenter := mmrtrAdd(center, mmrtrScale(radial, majorR))

		for j := 0; j <= minorSegs; j++ {
			vf := float64(j) / float64(minorSegs)
			phi := vf * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mmrtrNormalize(mmrtrAdd(mmrtrScale(radial, cp), mmrtrScale(w, sp)))
			p := mmrtrAdd(ringCenter, mmrtrScale(n, minorR))
			m.positions = append(m.positions, p)
			m.normals = append(m.normals, n)
			m.uvs = append(m.uvs, mmrtrVec2(uf*4.0, vf))
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + stride
			i2 := i1 + 1
			i3 := i0 + 1
			m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
		}
	}
}

// mmrtrAddSphere adds a UV sphere centered at center with radius r.
func mmrtrAddSphere(m *mmrtrSubmesh, center math3d.Vec3, r float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	if r < 1e-6 {
		return
	}
	base := uint32(len(m.positions))
	for i := 0; i <= rings; i++ {
		vf := float64(i) / float64(rings)
		phi := vf * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= segs; j++ {
			uf := float64(j) / float64(segs)
			theta := uf * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			n := mmrtrNormalize(mmrtrVec3(nx, ny, nz))
			p := mmrtrAdd(center, mmrtrScale(n, r))
			m.positions = append(m.positions, p)
			m.normals = append(m.normals, n)
			m.uvs = append(m.uvs, mmrtrVec2(uf, vf))
		}
	}
	stride := uint32(segs + 1)
	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + stride
			i2 := i1 + 1
			i3 := i0 + 1
			m.indices = append(m.indices, i0, i2, i1, i0, i3, i2)
		}
	}
}

// mmrtrGroups holds the multi-material submesh buckets for a mortar assembly.
type mmrtrGroups struct {
	barrel   *mmrtrSubmesh
	steel    *mmrtrSubmesh
	accent   *mmrtrSubmesh
	crate    *mmrtrSubmesh
	ammo     *mmrtrSubmesh
	trim     *mmrtrSubmesh
	rubber   *mmrtrSubmesh
	emissive *mmrtrSubmesh
}

func mmrtrNewGroups() *mmrtrGroups {
	return &mmrtrGroups{
		barrel:   &mmrtrSubmesh{},
		steel:    &mmrtrSubmesh{},
		accent:   &mmrtrSubmesh{},
		crate:    &mmrtrSubmesh{},
		ammo:     &mmrtrSubmesh{},
		trim:     &mmrtrSubmesh{},
		rubber:   &mmrtrSubmesh{},
		emissive: &mmrtrSubmesh{},
	}
}

func mmrtrHexToLinear(hex string) [3]float32 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float32{0.5, 0.5, 0.5}
	}
	hexVal := func(b byte) int {
		switch {
		case b >= '0' && b <= '9':
			return int(b - '0')
		case b >= 'a' && b <= 'f':
			return int(b-'a') + 10
		case b >= 'A' && b <= 'F':
			return int(b-'A') + 10
		default:
			return 0
		}
	}
	toLin := func(hi, lo byte) float32 {
		v := float64(hexVal(hi)*16+hexVal(lo)) / 255.0
		if v <= 0.04045 {
			return float32(v / 12.92)
		}
		return float32(math.Pow((v+0.055)/1.055, 2.4))
	}
	return [3]float32{toLin(s[0], s[1]), toLin(s[2], s[3]), toLin(s[4], s[5])}
}

func mmrtrColor(hex string) math3d.Vec4 {
	c := mmrtrHexToLinear(hex)
	return math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: 1}
}

type mmrtrPalette struct {
	barrel   scenemodel.Material
	steel    scenemodel.Material
	accent   scenemodel.Material
	crate    scenemodel.Material
	ammo     scenemodel.Material
	trim     scenemodel.Material
	rubber   scenemodel.Material
	emissive scenemodel.Material
}

func mmrtrBuildPalette(style string, lit bool) mmrtrPalette {
	var (
		barrelHex   = "#46513C" // olive-drab matte ordnance steel
		barrelRough = float32(0.56)
		barrelMetal = float32(0.35)

		steelHex   = "#2B3035" // parkerized dark gunmetal steel
		steelRough = float32(0.44)
		steelMetal = float32(0.84)

		accentHex   = "#B89C56" // machined brass / leadscrew
		accentRough = float32(0.34)
		accentMetal = float32(0.84)

		crateHex   = "#3D4B30" // olive military wooden ammo crate
		crateRough = float32(0.78)
		crateMetal = float32(0.04)

		ammoHex   = "#55633A" // olive mortar shell body
		ammoRough = float32(0.50)
		ammoMetal = float32(0.32)

		trimHex   = "#C9A438" // ordnance yellow band / latches
		trimRough = float32(0.50)
		trimMetal = float32(0.18)

		rubberHex   = "#1B1D1F" // matte rubber pads & optic eyecup
		rubberRough = float32(0.86)
		rubberMetal = float32(0.02)

		emissHex   = "#48FF7A" // illuminated optical reticle green
		emissRough = float32(0.18)
		emissMetal = float32(0.05)
		emissMult  = float32(1.45)
	)

	switch style {
	case "siege":
		barrelHex = "#7E6338" // cast bronze with warm patina
		barrelRough = 0.40
		barrelMetal = 0.84

		steelHex = "#282A2E" // forged wrought iron
		steelRough = 0.56
		steelMetal = 0.85

		accentHex = "#5B4128" // heavy weathered oak sled timber
		accentRough = 0.84
		accentMetal = 0.0

		crateHex = "#7E7B74" // carved quarry stone mortar balls & chocks
		crateRough = 0.90
		crateMetal = 0.0

		ammoHex = "#232528" // cast-iron bomb spheres
		ammoRough = 0.58
		ammoMetal = 0.80

		trimHex = "#9E8357" // hemp rope / wooden fuse plugs & keg oak
		trimRough = 0.88
		trimMetal = 0.0

		rubberHex = "#2A211B" // tarred oak wedges & charred breech chocks
		rubberRough = 0.88
		rubberMetal = 0.0

		emissHex = "#FF6B1A" // glowing slow-match brazier ember
		emissRough = 0.65
		emissMetal = 0.0
		emissMult = 1.65

	case "plasma":
		barrelHex = "#3A434E" // matte titanium-slate alloy
		barrelRough = 0.36
		barrelMetal = 0.78

		steelHex = "#1E232A" // dark carbon-steel tripod chassis
		steelRough = 0.38
		steelMetal = 0.86

		accentHex = "#7E8A96" // brushed titanium heatsink cooling fins
		accentRough = 0.28
		accentMetal = 0.88

		crateHex = "#2A3038" // tactical composite canister rack
		crateRough = 0.50
		crateMetal = 0.28

		ammoHex = "#324A5E" // anodized energy canister casing
		ammoRough = 0.34
		ammoMetal = 0.76

		trimHex = "#D4742C" // hazard amber warning trim
		trimRough = 0.46
		trimMetal = 0.16

		rubberHex = "#171A1F" // armored hydraulic cables & foot pads
		rubberRough = 0.82
		rubberMetal = 0.05

		emissHex = "#28E8FF" // glowing cyan electromagnetic accelerator coils
		emissRough = 0.14
		emissMetal = 0.10
		emissMult = 1.85
	}

	if !lit {
		switch style {
		case "siege":
			emissHex = "#2C2826"
		case "plasma":
			emissHex = "#1E4652"
		default:
			emissHex = "#1A2B22"
		}
		emissMult = 0
	}

	emissCol := mmrtrColor(emissHex)
	emissVec := math3d.Vec3{
		X: emissCol.X * emissMult,
		Y: emissCol.Y * emissMult,
		Z: emissCol.Z * emissMult,
	}

	return mmrtrPalette{
		barrel: scenemodel.Material{
			Name:      "mortar_barrel",
			BaseColor: mmrtrColor(barrelHex),
			Roughness: barrelRough,
			Metallic:  barrelMetal,
		},
		steel: scenemodel.Material{
			Name:      "mortar_steel",
			BaseColor: mmrtrColor(steelHex),
			Roughness: steelRough,
			Metallic:  steelMetal,
		},
		accent: scenemodel.Material{
			Name:      "mortar_accent",
			BaseColor: mmrtrColor(accentHex),
			Roughness: accentRough,
			Metallic:  accentMetal,
		},
		crate: scenemodel.Material{
			Name:      "mortar_crate",
			BaseColor: mmrtrColor(crateHex),
			Roughness: crateRough,
			Metallic:  crateMetal,
		},
		ammo: scenemodel.Material{
			Name:      "mortar_ammo",
			BaseColor: mmrtrColor(ammoHex),
			Roughness: ammoRough,
			Metallic:  ammoMetal,
		},
		trim: scenemodel.Material{
			Name:      "mortar_trim",
			BaseColor: mmrtrColor(trimHex),
			Roughness: trimRough,
			Metallic:  trimMetal,
		},
		rubber: scenemodel.Material{
			Name:      "mortar_rubber",
			BaseColor: mmrtrColor(rubberHex),
			Roughness: rubberRough,
			Metallic:  rubberMetal,
		},
		emissive: scenemodel.Material{
			Name:      "mortar_emissive",
			BaseColor: emissCol,
			Roughness: emissRough,
			Metallic:  emissMetal,
			Emissive:  emissVec,
		},
	}
}

// mmrtrAddFinnedShell adds a detailed 81mm finned mortar shell oriented along axis from tail base p0.
func mmrtrAddFinnedShell(g *mmrtrGroups, p0, axis math3d.Vec3, length, radius float64) {
	w := mmrtrNormalize(axis)
	u, v := mmrtrOrthoBasis(w)

	// Lathe profile: tail boom + ogive warhead body.
	pts := []mmrtrProfilePt{
		{0.00 * length, 0.24 * radius},
		{0.28 * length, 0.24 * radius},
		{0.36 * length, 0.56 * radius},
		{0.52 * length, 0.96 * radius},
		{0.66 * length, 1.00 * radius},
		{0.80 * length, 0.82 * radius},
		{0.91 * length, 0.42 * radius},
		{0.93 * length, 0.34 * radius},
	}
	mmrtrAddLathe(g.ammo, p0, w, pts, 14, true, true)

	// Yellow ordnance identification band around shoulder.
	bandP0 := mmrtrAdd(p0, mmrtrScale(w, 0.68*length))
	bandP1 := mmrtrAdd(p0, mmrtrScale(w, 0.75*length))
	mmrtrAddCylinder(g.trim, bandP0, bandP1, 1.015*radius, 0.96*radius, 14, false, false)

	// Machined brass nose fuse cone.
	fuseP0 := mmrtrAdd(p0, mmrtrScale(w, 0.91*length))
	fuseP1 := mmrtrAdd(p0, mmrtrScale(w, 1.00*length))
	mmrtrAddCylinder(g.accent, fuseP0, fuseP1, 0.35*radius, 0.08*radius, 12, false, true)

	// 6 radial tail stabilizer fins.
	finLen := 0.24 * length
	finThick := 0.08 * radius
	finSpan := 0.86 * radius
	finCenterT := 0.13 * length
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mmrtrNormalize(mmrtrAdd(mmrtrScale(u, ca), mmrtrScale(v, sa)))
		tang := mmrtrNormalize(mmrtrCross(w, rad))
		fc := mmrtrAdd(p0, mmrtrAdd(mmrtrScale(w, finCenterT), mmrtrScale(rad, finSpan*0.5+0.15*radius)))
		mmrtrAddOrientedBox(g.steel, fc, rad, tang, w, finSpan*0.5, finThick*0.5, finLen*0.5)
	}
}

// mmrtrBuildInfantry builds a modern 81mm infantry trench mortar with circular ribbed baseplate, bipod, optical sight, and ammo crate.
func mmrtrBuildInfantry(g *mmrtrGroups, w, d, h, elevDeg float64, ammo, lit bool, rng *mmrtrRNG) {
	defW, defD, defH := mmrtrDefaultDims("infantry")
	sx, sz, sy := w/defW, d/defD, h/defH
	scaleR := 0.5 * (sx + sz)

	elevRad := elevDeg * math.Pi / 180.0
	bDir := mmrtrNormalize(mmrtrVec3(0, math.Sin(elevRad), math.Cos(elevRad)))
	bUp := mmrtrNormalize(mmrtrVec3(0, math.Cos(elevRad), -math.Sin(elevRad)))
	bRight := mmrtrVec3(1, 0, 0)

	// 1. Heavy ribbed circular recoil baseplate anchored at y = 0.
	baseZ := -0.34 * sz
	plateR := 0.33 * scaleR
	plateH := 0.055 * sy
	plateCenter := mmrtrVec3(0, 0, baseZ)

	// Ground-biting lower spade ring and main circular dish.
	mmrtrAddCylinder(g.steel, mmrtrVec3(0, 0, baseZ), mmrtrVec3(0, plateH*0.55, baseZ), plateR*1.03, plateR, 24, true, true)
	mmrtrAddCylinder(g.barrel, mmrtrVec3(0, plateH*0.55, baseZ), mmrtrVec3(0, plateH, baseZ), plateR*0.97, plateR*0.92, 24, false, true)
	mmrtrAddTorus(g.steel, mmrtrVec3(0, plateH, baseZ), mmrtrVec3(0, 1, 0), plateR*0.92, 0.018*scaleR, 24, 8)

	// 8 radial stiffening ribs on top of baseplate + 4 perimeter ground spades.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mmrtrVec3(ca, 0, sa)
		tang := mmrtrVec3(-sa, 0, ca)
		ribLen := plateR * 0.68
		ribCenter := mmrtrAdd(plateCenter, mmrtrAdd(mmrtrVec3(0, plateH+0.016*sy, 0), mmrtrScale(rad, plateR*0.54)))
		mmrtrAddOrientedBox(g.steel, ribCenter, rad, mmrtrVec3(0, 1, 0), tang, ribLen*0.5, 0.018*sy, 0.014*scaleR)
		if i%2 == 0 {
			spadeC := mmrtrAdd(plateCenter, mmrtrAdd(mmrtrVec3(0, plateH*0.32, 0), mmrtrScale(rad, plateR*0.98)))
			mmrtrAddOrientedBox(g.steel, spadeC, rad, mmrtrVec3(0, 1, 0), tang, 0.045*scaleR, plateH*0.32, 0.032*scaleR)
		}
	}

	// Central swivel socket cup.
	socketY := plateH + 0.055*sy
	socketCenter := mmrtrVec3(0, socketY, baseZ)
	mmrtrAddCylinder(g.steel, mmrtrVec3(0, plateH*0.8, baseZ), mmrtrVec3(0, socketY+0.02*sy, baseZ), 0.11*scaleR, 0.095*scaleR, 18, false, true)
	mmrtrAddTorus(g.steel, mmrtrVec3(0, socketY+0.02*sy, baseZ), mmrtrVec3(0, 1, 0), 0.088*scaleR, 0.018*scaleR, 18, 8)

	// 2. 81mm smoothbore mortar barrel tube pitched by -elev.
	barrelLen := 1.32 * sy
	barrelR := 0.054 * scaleR
	boreR := 0.040 * scaleR

	// Ball-and-socket breech joint seated in baseplate cup.
	mmrtrAddSphere(g.steel, socketCenter, barrelR*1.12, 10, 16)

	// Reinforced breech cap behind socket.
	breechStart := mmrtrAdd(socketCenter, mmrtrScale(bDir, 0.03*sy))
	breechEnd := mmrtrAdd(socketCenter, mmrtrScale(bDir, 0.22*sy))
	mmrtrAddCylinder(g.steel, breechStart, breechEnd, barrelR*1.32, barrelR*1.18, 20, true, true)
	// Firing pin housing lug & carry loop at breech.
	mmrtrAddTorus(g.steel, mmrtrAdd(socketCenter, mmrtrScale(bDir, 0.10*sy)), bDir, barrelR*1.28, 0.012*scaleR, 18, 8)

	// Main hollow smoothbore mortar tube.
	muzzlePos := mmrtrAdd(socketCenter, mmrtrScale(bDir, barrelLen))
	mmrtrAddHollowTube(g.barrel, breechEnd, muzzlePos, barrelR*1.04, barrelR, boreR, 22)

	// Heat-dissipation cooling ribs along lower-middle barrel.
	for i := 0; i < 6; i++ {
		t := (0.28 + float64(i)*0.042) * barrelLen
		c := mmrtrAdd(socketCenter, mmrtrScale(bDir, t))
		mmrtrAddTorus(g.barrel, c, bDir, barrelR*1.06, 0.008*scaleR, 20, 6)
	}

	// Reinforced muzzle collar & blast-attenuator ring.
	muzzleRingPos := mmrtrAdd(socketCenter, mmrtrScale(bDir, barrelLen-0.045*sy))
	mmrtrAddCylinder(g.steel, muzzleRingPos, muzzlePos, barrelR*1.24, barrelR*1.28, 22, true, false)
	mmrtrAddTorus(g.steel, muzzlePos, bDir, barrelR*1.20, 0.011*scaleR, 22, 8)

	// 3. Adjustable steel bipod & elevation/traverse mechanism.
	clampT := 0.56 * barrelLen
	clampPos := mmrtrAdd(socketCenter, mmrtrScale(bDir, clampT))

	// Heavy hinged barrel clamping collar.
	c0 := mmrtrAdd(clampPos, mmrtrScale(bDir, -0.065*sy))
	c1 := mmrtrAdd(clampPos, mmrtrScale(bDir, 0.065*sy))
	mmrtrAddCylinder(g.steel, c0, c1, barrelR*1.36, barrelR*1.36, 20, true, true)
	// Twin recoil shock-absorber cylinders beneath barrel collar.
	yokePos := mmrtrAdd(clampPos, mmrtrScale(bUp, -0.15*sy))
	for _, side := range []float64{-1, 1} {
		shTop := mmrtrAdd(clampPos, mmrtrAdd(mmrtrScale(bRight, side*0.062*scaleR), mmrtrScale(bUp, -0.02*sy)))
		shBot := mmrtrAdd(yokePos, mmrtrScale(bRight, side*0.062*scaleR))
		mmrtrAddCylinder(g.steel, shTop, shBot, 0.022*scaleR, 0.022*scaleR, 12, true, true)
		mmrtrAddCylinder(g.rubber, mmrtrAdd(shTop, mmrtrScale(mmrtrSub(shBot, shTop), 0.35)),
			mmrtrAdd(shTop, mmrtrScale(mmrtrSub(shBot, shTop), 0.65)), 0.026*scaleR, 0.026*scaleR, 12, true, true)
	}

	// Traversing cross-bar & handwheel.
	travL := mmrtrAdd(yokePos, mmrtrScale(bRight, -0.16*scaleR))
	travR := mmrtrAdd(yokePos, mmrtrScale(bRight, 0.16*scaleR))
	mmrtrAddCylinder(g.steel, travL, travR, 0.024*scaleR, 0.024*scaleR, 14, true, true)
	mmrtrAddCylinder(g.accent, mmrtrAdd(yokePos, mmrtrScale(bRight, -0.11*scaleR)),
		mmrtrAdd(yokePos, mmrtrScale(bRight, 0.11*scaleR)), 0.015*scaleR, 0.015*scaleR, 12, false, false)
	// Traverse crank wheel on right end.
	mmrtrAddTorus(g.steel, mmrtrAdd(travR, mmrtrScale(bRight, 0.02*scaleR)), bRight, 0.042*scaleR, 0.008*scaleR, 14, 6)
	mmrtrAddCylinder(g.rubber, mmrtrAdd(travR, mmrtrScale(bRight, 0.02*scaleR)),
		mmrtrAdd(travR, mmrtrScale(bRight, 0.06*scaleR)), 0.010*scaleR, 0.010*scaleR, 10, true, true)

	// Elevating screw gear housing & vertical brass leadscrew column down to bipod apex.
	apexPos := mmrtrVec3(0, math.Max(0.28*sy, float64(yokePos.Y)-0.26*sy), float64(yokePos.Z)+0.06*sz)
	mmrtrAddCylinder(g.steel, apexPos, yokePos, 0.032*scaleR, 0.036*scaleR, 14, true, true)
	mmrtrAddCylinder(g.accent, mmrtrAdd(apexPos, mmrtrVec3(0, 0.03*sy, 0)),
		mmrtrAdd(yokePos, mmrtrVec3(0, -0.02*sy, 0)), 0.022*scaleR, 0.022*scaleR, 12, false, false)

	// Elevation hand-crank on right side of apex gear housing.
	crankBase := mmrtrAdd(apexPos, mmrtrVec3(0.03*scaleR, 0.04*sy, 0))
	crankTip := mmrtrAdd(crankBase, mmrtrVec3(0.11*scaleR, 0, 0))
	mmrtrAddCylinder(g.steel, crankBase, crankTip, 0.014*scaleR, 0.012*scaleR, 10, true, true)
	mmrtrAddTorus(g.steel, crankTip, bRight, 0.052*scaleR, 0.009*scaleR, 16, 6)
	mmrtrAddCylinder(g.rubber, mmrtrAdd(crankTip, mmrtrVec3(0, 0.048*scaleR, 0)),
		mmrtrAdd(crankTip, mmrtrVec3(0.055*scaleR, 0.048*scaleR, 0)), 0.011*scaleR, 0.011*scaleR, 10, true, true)

	// Twin splayed bipod legs with spade feet resting at y = 0.
	footZ := float64(apexPos.Z) + 0.34*sz
	footX := 0.38 * sx
	leftFoot := mmrtrVec3(-footX, 0.02*sy, footZ)
	rightFoot := mmrtrVec3(footX, 0.02*sy, footZ)

	for _, foot := range []math3d.Vec3{leftFoot, rightFoot} {
		// Upper tubular leg + telescoping lower leg.
		mid := mmrtrAdd(apexPos, mmrtrScale(mmrtrSub(foot, apexPos), 0.56))
		mmrtrAddCylinder(g.steel, apexPos, mid, 0.025*scaleR, 0.023*scaleR, 14, true, true)
		mmrtrAddCylinder(g.barrel, mid, foot, 0.020*scaleR, 0.018*scaleR, 14, true, true)
		// Locking collar at telescope joint.
		mmrtrAddCylinder(g.accent, mmrtrAdd(mid, mmrtrScale(mmrtrSub(foot, apexPos), -0.05)),
			mmrtrAdd(mid, mmrtrScale(mmrtrSub(foot, apexPos), 0.05)), 0.029*scaleR, 0.029*scaleR, 12, true, true)
		// Ground spade foot plate.
		fx, fz := float64(foot.X), float64(foot.Z)
		mmrtrAddBox(g.steel, fx-0.065*scaleR, 0, fz-0.075*scaleR, fx+0.065*scaleR, 0.028*sy, fz+0.075*scaleR)
		mmrtrAddBox(g.rubber, fx-0.055*scaleR, 0.028*sy, fz-0.055*scaleR, fx+0.055*scaleR, 0.040*sy, fz+0.055*scaleR)
	}
	// Cross-stay spreader bar between legs.
	stayL := mmrtrAdd(apexPos, mmrtrScale(mmrtrSub(leftFoot, apexPos), 0.62))
	stayR := mmrtrAdd(apexPos, mmrtrScale(mmrtrSub(rightFoot, apexPos), 0.62))
	mmrtrAddCylinder(g.steel, stayL, stayR, 0.011*scaleR, 0.011*scaleR, 10, true, true)

	// 4. Optical collimator sight on left dovetail bracket.
	sightMount := mmrtrAdd(travL, mmrtrVec3(-0.03*scaleR, 0.04*sy, 0))
	mmrtrAddCylinder(g.steel, travL, sightMount, 0.018*scaleR, 0.016*scaleR, 10, true, true)
	sightBody := mmrtrAdd(sightMount, mmrtrVec3(-0.04*scaleR, 0.07*sy, 0.01*sz))
	mmrtrAddBox(g.steel,
		float64(sightBody.X)-0.042*scaleR, float64(sightBody.Y)-0.045*sy, float64(sightBody.Z)-0.055*scaleR,
		float64(sightBody.X)+0.042*scaleR, float64(sightBody.Y)+0.045*sy, float64(sightBody.Z)+0.055*scaleR)
	// Elevation drum dial & rubber eyecup.
	mmrtrAddCylinder(g.accent, mmrtrAdd(sightBody, mmrtrVec3(0, 0.045*sy, 0)),
		mmrtrAdd(sightBody, mmrtrVec3(0, 0.085*sy, 0)), 0.026*scaleR, 0.024*scaleR, 14, true, true)
	mmrtrAddCylinder(g.rubber, mmrtrAdd(sightBody, mmrtrVec3(0, 0, -0.055*scaleR)),
		mmrtrAdd(sightBody, mmrtrVec3(0, 0, -0.095*scaleR)), 0.022*scaleR, 0.028*scaleR, 14, true, true)
	// Glowing / tinted collimator objective lens.
	lensP0 := mmrtrAdd(sightBody, mmrtrVec3(0, 0, 0.052*scaleR))
	lensP1 := mmrtrAdd(sightBody, mmrtrVec3(0, 0, 0.072*scaleR))
	mmrtrAddCylinder(g.emissive, lensP0, lensP1, 0.024*scaleR, 0.022*scaleR, 14, true, true)
	if !lit {
		// Keep subtle lens bezel highlight even when unlit.
		mmrtrAddTorus(g.steel, lensP1, mmrtrVec3(0, 0, 1), 0.025*scaleR, 0.005*scaleR, 14, 6)
	}

	// 5. Optional green military ammo crate & finned mortar shells beside baseplate.
	if ammo {
		yaw := rng.rangeFloat(-0.22, 0.22)
		cy, syaw := math.Cos(yaw), math.Sin(yaw)
		cX := mmrtrVec3(cy, 0, syaw)
		cY := mmrtrVec3(0, 1, 0)
		cZ := mmrtrVec3(-syaw, 0, cy)

		crateW := 0.44 * scaleR
		crateH := 0.24 * sy
		crateD := 0.30 * scaleR
		crateCenter := mmrtrVec3(0.56*sx, crateH*0.5, baseZ+0.08*sz)

		// Open-top wooden crate (floor + 4 walls + corner cleats + brass latches).
		wallT := 0.022 * scaleR
		// Floor
		mmrtrAddOrientedBox(g.crate, mmrtrAdd(crateCenter, mmrtrVec3(0, -crateH*0.5+wallT*0.5, 0)),
			cX, cY, cZ, crateW*0.5, wallT*0.5, crateD*0.5)
		// Front & back walls
		for _, sgn := range []float64{-1, 1} {
			wc := mmrtrAdd(crateCenter, mmrtrScale(cZ, sgn*(crateD*0.5-wallT*0.5)))
			mmrtrAddOrientedBox(g.crate, wc, cX, cY, cZ, crateW*0.5, crateH*0.5, wallT*0.5)
			// Reinforcement slats
			mmrtrAddOrientedBox(g.steel, mmrtrAdd(wc, mmrtrScale(cZ, sgn*wallT*0.55)),
				cX, cY, cZ, crateW*0.48, 0.016*sy, 0.007*scaleR)
		}
		// Left & right walls
		for _, sgn := range []float64{-1, 1} {
			wc := mmrtrAdd(crateCenter, mmrtrScale(cX, sgn*(crateW*0.5-wallT*0.5)))
			mmrtrAddOrientedBox(g.crate, wc, cX, cY, cZ, wallT*0.5, crateH*0.5, crateD*0.5-wallT)
			// Carry handles
			hc := mmrtrAdd(wc, mmrtrAdd(mmrtrScale(cX, sgn*0.018*scaleR), mmrtrVec3(0, 0.03*sy, 0)))
			mmrtrAddOrientedBox(g.trim, hc, cX, cY, cZ, 0.009*scaleR, 0.015*sy, 0.055*scaleR)
		}
		// Brass front latches
		for _, lx := range []float64{-0.12 * scaleR, 0.12 * scaleR} {
			lc := mmrtrAdd(crateCenter, mmrtrAdd(mmrtrScale(cX, lx), mmrtrAdd(mmrtrScale(cZ, crateD*0.5+0.008*scaleR), mmrtrVec3(0, crateH*0.26, 0))))
			mmrtrAddOrientedBox(g.trim, lc, cX, cY, cZ, 0.018*scaleR, 0.032*sy, 0.008*scaleR)
		}

		// 4 upright finned mortar shells inside the open crate.
		shellLen := 0.42 * sy
		shellR := 0.038 * scaleR
		for i := 0; i < 4; i++ {
			ox := (-0.135 + float64(i)*0.09) * scaleR
			oz := rng.rangeFloat(-0.025, 0.025) * scaleR
			tiltX := rng.rangeFloat(-0.05, 0.05)
			tiltZ := rng.rangeFloat(-0.05, 0.05)
			shBase := mmrtrAdd(crateCenter, mmrtrAdd(mmrtrScale(cX, ox), mmrtrAdd(mmrtrScale(cZ, oz), mmrtrVec3(0, -crateH*0.5+wallT, 0))))
			shAxis := mmrtrNormalize(mmrtrVec3(tiltX, 1, tiltZ))
			mmrtrAddFinnedShell(g, shBase, shAxis, shellLen, shellR)
		}

		// 2 ready shells resting horizontally on the ground near the baseplate.
		for i := 0; i < 2; i++ {
			rx := -0.46*sx - float64(i)*0.11*scaleR
			rz := baseZ + 0.14*sz + float64(i)*0.06*sz
			rYaw := 0.35 + float64(i)*0.22 + rng.rangeFloat(-0.08, 0.08)
			axis := mmrtrNormalize(mmrtrVec3(math.Sin(rYaw), 0, math.Cos(rYaw)))
			mmrtrAddFinnedShell(g, mmrtrVec3(rx, shellR*1.02, rz), axis, shellLen, shellR)
		}
	}
}

// mmrtrBuildSiege builds a medieval cast-bronze siege bombard mortar on an iron-strapped oak sled bed with iron/stone bombs and powder barrel.
func mmrtrBuildSiege(g *mmrtrGroups, w, d, h, elevDeg float64, ammo, lit bool, rng *mmrtrRNG) {
	defW, defD, defH := mmrtrDefaultDims("siege")
	sx, sz, sy := w/defW, d/defD, h/defH
	scaleR := 0.5 * (sx + sz)

	elevRad := elevDeg * math.Pi / 180.0
	bDir := mmrtrNormalize(mmrtrVec3(0, math.Sin(elevRad), math.Cos(elevRad)))
	bUp := mmrtrNormalize(mmrtrVec3(0, math.Cos(elevRad), -math.Sin(elevRad)))
	bRight := mmrtrVec3(1, 0, 0)

	// 1. Massive iron-strapped oak sled bed anchored at y = 0.
	bedW := 0.96 * sx
	bedL := 1.48 * sz
	skidH := 0.14 * sy
	skidW := 0.18 * sx
	deckH := 0.11 * sy
	deckTop := skidH + deckH

	// Twin longitudinal oak sled runners with chamfered front/rear noses.
	for _, side := range []float64{-1, 1} {
		cx := side * (bedW*0.5 - skidW*0.5)
		mmrtrAddBox(g.accent, cx-skidW*0.5, 0, -bedL*0.44, cx+skidW*0.5, skidH, bedL*0.44)
		// Upturned front & rear sled tips.
		for _, end := range []float64{-1, 1} {
			tipCenter := mmrtrVec3(cx, skidH*0.58, end*bedL*0.48)
			tipAxisZ := mmrtrNormalize(mmrtrVec3(0, end*0.35, 1))
			tipAxisY := mmrtrNormalize(mmrtrCross(tipAxisZ, bRight))
			mmrtrAddOrientedBox(g.accent, tipCenter, bRight, tipAxisY, tipAxisZ, skidW*0.48, skidH*0.40, bedL*0.07)
		}
	}

	// Heavy cross-plank oak deck.
	plankCount := 7
	plankL := (bedL * 0.86) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		z0 := -bedL*0.43 + float64(i)*plankL + 0.008*sz
		z1 := z0 + plankL - 0.016*sz
		mmrtrAddBox(g.accent, -bedW*0.52, skidH, z0, bedW*0.52, deckTop, z1)
	}

	// Heavy ribbed iron recoil anchor plate bolted onto the deck under the mortar breech.
	mmrtrAddBox(g.steel, -bedW*0.36, deckTop, -bedL*0.30, bedW*0.36, deckTop+0.032*sy, bedL*0.24)
	for i := 0; i < 4; i++ {
		rz := -bedL*0.24 + float64(i)*bedL*0.14
		mmrtrAddBox(g.steel, -bedW*0.35, deckTop+0.032*sy, rz-0.016*sz, bedW*0.35, deckTop+0.052*sy, rz+0.016*sz)
	}

	// Raised oak side cheek walls supporting the mortar trunnions.
	cheekInnerX := 0.25 * sx
	cheekThick := 0.14 * sx
	cheekH := 0.34 * sy
	cheekTop := deckTop + cheekH
	for _, side := range []float64{-1, 1} {
		x0 := side * cheekInnerX
		x1 := side * (cheekInnerX + cheekThick)
		// Main cheek body + rear stepped tail.
		mmrtrAddBox(g.accent, x0, deckTop, -bedL*0.24, x1, cheekTop, bedL*0.26)
		mmrtrAddBox(g.accent, x0, deckTop, -bedL*0.38, x1, deckTop+cheekH*0.58, -bedL*0.24)

		// Forged wrought-iron strapping bands wrapping the cheek and deck.
		for _, bz := range []float64{-bedL * 0.18, bedL * 0.02, bedL * 0.20} {
			mmrtrAddBox(g.steel, x0-side*0.012*sx, deckTop-0.02*sy, bz-0.028*sz,
				x1+side*0.012*sx, cheekTop+0.016*sy, bz+0.028*sz)
			// Rivet bolt heads.
			boltX := side * (cheekInnerX + cheekThick + 0.016*sx)
			mmrtrAddSphere(g.steel, mmrtrVec3(boltX, deckTop+cheekH*0.25, bz), 0.018*scaleR, 6, 8)
			mmrtrAddSphere(g.steel, mmrtrVec3(boltX, deckTop+cheekH*0.75, bz), 0.018*scaleR, 6, 8)
		}
	}

	// 4 forged iron hauling rings on the sled corners.
	for _, sxSgn := range []float64{-1, 1} {
		for _, szSgn := range []float64{-1, 1} {
			ringC := mmrtrVec3(sxSgn*(bedW*0.52+0.02*scaleR), skidH+deckH*0.5, szSgn*bedL*0.38)
			mmrtrAddTorus(g.steel, ringC, bRight, 0.048*scaleR, 0.012*scaleR, 14, 6)
		}
	}

	// 2. Squat thick-walled cast-bronze bombard mortar pitched by -elev.
	trunnionY := cheekTop + 0.01*sy
	trunnionZ := 0.02 * sz
	trunnionCenter := mmrtrVec3(0, trunnionY, trunnionZ)

	// Cylindrical bronze trunnions seated on cheeks with wrought-iron cap-squares.
	trunnionSpan := cheekInnerX + cheekThick*0.92
	mmrtrAddCylinder(g.barrel, mmrtrVec3(-trunnionSpan, trunnionY, trunnionZ),
		mmrtrVec3(trunnionSpan, trunnionY, trunnionZ), 0.068*scaleR, 0.068*scaleR, 16, true, true)
	for _, side := range []float64{-1, 1} {
		cx := side * (cheekInnerX + cheekThick*0.5)
		mmrtrAddTorus(g.steel, mmrtrVec3(cx, trunnionY, trunnionZ), bRight, 0.075*scaleR, 0.018*scaleR, 14, 6)
	}

	// Bombard barrel centered on trunnion pivot.
	breechBack := 0.34 * sy
	muzzleFwd := 0.72 * sy
	totalLen := breechBack + muzzleFwd
	breechOrigin := mmrtrAdd(trunnionCenter, mmrtrScale(bDir, -breechBack))
	maxR := 0.22 * scaleR
	boreR := 0.135 * scaleR

	// Lathe-turned cast-bronze exterior silhouette (cascabel, bulbous powder chamber, reinforcing bands, flared tulip muzzle).
	bombardProfile := []mmrtrProfilePt{
		{0.00 * totalLen, 0.04 * maxR},
		{0.04 * totalLen, 0.32 * maxR}, // cascabel pommel
		{0.08 * totalLen, 0.22 * maxR},
		{0.12 * totalLen, 0.72 * maxR}, // rear powder chamber
		{0.24 * totalLen, 0.90 * maxR},
		{0.34 * totalLen, 0.96 * maxR},
		{0.38 * totalLen, 1.05 * maxR}, // breech reinforcing ring
		{0.44 * totalLen, 0.96 * maxR},
		{0.68 * totalLen, 0.92 * maxR}, // main chase
		{0.72 * totalLen, 1.02 * maxR}, // chase astragal band
		{0.77 * totalLen, 0.92 * maxR},
		{0.92 * totalLen, 0.96 * maxR},
		{0.97 * totalLen, 1.12 * maxR}, // flared muzzle tulip
		{1.00 * totalLen, 1.04 * maxR},
	}
	mmrtrAddLathe(g.barrel, breechOrigin, bDir, bombardProfile, 26, true, false)

	// Recessed hollow mortar bore & muzzle lip.
	boreStart := mmrtrAdd(breechOrigin, mmrtrScale(bDir, 0.36*totalLen))
	muzzlePos := mmrtrAdd(breechOrigin, mmrtrScale(bDir, totalLen))
	// Inner bore wall (normals inward) + annular muzzle lip.
	wAxis := bDir
	uAxis, vAxis := mmrtrOrthoBasis(wAxis)
	segs := 26
	baseIdx := uint32(len(g.barrel.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mmrtrAdd(mmrtrScale(uAxis, ca), mmrtrScale(vAxis, sa))
		nIn := mmrtrScale(rad, -1)
		g.barrel.positions = append(g.barrel.positions,
			mmrtrAdd(boreStart, mmrtrScale(rad, boreR)),
			mmrtrAdd(muzzlePos, mmrtrScale(rad, boreR)),
		)
		g.barrel.normals = append(g.barrel.normals, nIn, nIn)
		g.barrel.uvs = append(g.barrel.uvs, mmrtrVec2(frac, 0), mmrtrVec2(frac, totalLen*0.64))
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		g.barrel.indices = append(g.barrel.indices, i0, i0+3, i0+2, i0, i0+1, i0+3)
	}
	// Bore floor cap.
	mmrtrAddCylinder(g.steel, boreStart, mmrtrAdd(boreStart, mmrtrScale(wAxis, 0.02*sy)), boreR*0.99, boreR*0.99, segs, false, true)
	// Muzzle annular rim connecting boreR to 1.04*maxR.
	rimBase := uint32(len(g.barrel.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mmrtrAdd(mmrtrScale(uAxis, ca), mmrtrScale(vAxis, sa))
		g.barrel.positions = append(g.barrel.positions,
			mmrtrAdd(muzzlePos, mmrtrScale(rad, boreR)),
			mmrtrAdd(muzzlePos, mmrtrScale(rad, 1.04*maxR)),
		)
		g.barrel.normals = append(g.barrel.normals, wAxis, wAxis)
		g.barrel.uvs = append(g.barrel.uvs, mmrtrVec2(frac, 0), mmrtrVec2(frac, 1))
	}
	for i := 0; i < segs; i++ {
		i0 := rimBase + uint32(i*2)
		g.barrel.indices = append(g.barrel.indices, i0, i0+1, i0+3, i0, i0+3, i0+2)
	}

	// Cast-bronze lifting dolphin loop on top of chase + touch-hole priming pan near breech.
	dolphinC := mmrtrAdd(breechOrigin, mmrtrAdd(mmrtrScale(bDir, 0.58*totalLen), mmrtrScale(bUp, maxR*0.98)))
	mmrtrAddTorus(g.barrel, dolphinC, bRight, 0.068*scaleR, 0.016*scaleR, 16, 6)
	panC := mmrtrAdd(breechOrigin, mmrtrAdd(mmrtrScale(bDir, 0.22*totalLen), mmrtrScale(bUp, maxR*0.92)))
	mmrtrAddOrientedBox(g.steel, panC, bRight, bUp, bDir, 0.032*scaleR, 0.016*scaleR, 0.040*scaleR)

	// 3. Elevation quoin (aiming wedge) wedged under the bronze breech.
	quoinZ := float64(breechOrigin.Z) + 0.06*sz
	quoinH := math.Max(0.08*sy, float64(breechOrigin.Y)-deckTop-0.02*sy)
	mmrtrAddBox(g.rubber, -0.18*sx, deckTop+0.032*sy, quoinZ-0.14*sz, 0.18*sx, deckTop+0.032*sy+quoinH*0.72, quoinZ+0.14*sz)
	mmrtrAddCylinder(g.steel, mmrtrVec3(0, deckTop+0.032*sy+quoinH*0.36, quoinZ-0.14*sz),
		mmrtrVec3(0, deckTop+0.032*sy+quoinH*0.36, quoinZ-0.24*sz), 0.016*scaleR, 0.016*scaleR, 10, true, true)

	// 4. Wrought-iron slow-match brazier / linstock post at rear left corner of sled.
	postX := -bedW*0.44 - 0.10*sx
	postZ := -bedL * 0.36
	postH := 0.88 * sy
	mmrtrAddCylinder(g.steel, mmrtrVec3(postX, 0, postZ), mmrtrVec3(postX, postH, postZ), 0.022*scaleR, 0.018*scaleR, 10, true, true)
	mmrtrAddCylinder(g.steel, mmrtrVec3(postX, postH-0.02*sy, postZ), mmrtrVec3(postX, postH+0.11*sy, postZ), 0.045*scaleR, 0.088*scaleR, 12, true, true)
	// Glowing slow-match ember coal bed inside firepot.
	mmrtrAddSphere(g.emissive, mmrtrVec3(postX, postH+0.095*sy, postZ), 0.056*scaleR, 8, 12)
	if lit {
		mmrtrAddSphere(g.emissive, mmrtrVec3(postX+0.02*scaleR, postH+0.125*sy, postZ-0.01*scaleR), 0.026*scaleR, 6, 10)
	}

	// 5. Optional pyramid of cast-iron/stone bombs & hooped oak gunpowder barrel beside the sled.
	if ammo {
		bombR := 0.115 * scaleR
		stackX := bedW*0.5 + 0.32*sx
		stackZ := 0.14 * sz

		// Timber bomb chock frame on ground.
		frameHalf := bombR * 2.15
		mmrtrAddBox(g.accent, stackX-frameHalf, 0, stackZ-frameHalf, stackX+frameHalf, 0.045*sy, stackZ-frameHalf+0.05*scaleR)
		mmrtrAddBox(g.accent, stackX-frameHalf, 0, stackZ+frameHalf-0.05*scaleR, stackX+frameHalf, 0.045*sy, stackZ+frameHalf)
		mmrtrAddBox(g.accent, stackX-frameHalf, 0, stackZ-frameHalf, stackX-frameHalf+0.05*scaleR, 0.045*sy, stackZ+frameHalf)
		mmrtrAddBox(g.accent, stackX+frameHalf-0.05*scaleR, 0, stackZ-frameHalf, stackX+frameHalf, 0.045*sy, stackZ+frameHalf)

		// 3 base bombs in triangle + 1 top bomb forming a classic pyramid.
		triR := bombR * 1.18
		for i := 0; i < 3; i++ {
			ang := float64(i)*2.0*math.Pi/3.0 + rng.rangeFloat(-0.08, 0.08)
			bx := stackX + math.Cos(ang)*triR
			bz := stackZ + math.Sin(ang)*triR
			bc := mmrtrVec3(bx, bombR, bz)
			target := g.ammo
			if i == 2 {
				target = g.crate // one carved stone mortar ball mixed with cast-iron bombs
			}
			mmrtrAddSphere(target, bc, bombR, 12, 16)
			// Wooden fuse plug on top.
			mmrtrAddCylinder(g.trim, mmrtrAdd(bc, mmrtrVec3(0, bombR*0.86, 0)),
				mmrtrAdd(bc, mmrtrVec3(0, bombR*1.20, 0)), 0.024*scaleR, 0.018*scaleR, 8, true, true)
		}
		topC := mmrtrVec3(stackX, bombR*(1.0+1.62), stackZ)
		mmrtrAddSphere(g.ammo, topC, bombR, 12, 16)
		mmrtrAddCylinder(g.trim, mmrtrAdd(topC, mmrtrVec3(0, bombR*0.86, 0)),
			mmrtrAdd(topC, mmrtrVec3(0, bombR*1.22, 0)), 0.024*scaleR, 0.018*scaleR, 8, true, true)

		// Hooped oak gunpowder barrel behind the bomb stack.
		kegX := bedW*0.5 + 0.30*sx
		kegZ := -0.44 * sz
		kegH := 0.56 * sy
		kegR := 0.17 * scaleR
		kegProfile := []mmrtrProfilePt{
			{0.00 * kegH, 0.80 * kegR},
			{0.18 * kegH, 0.94 * kegR},
			{0.50 * kegH, 1.00 * kegR},
			{0.82 * kegH, 0.94 * kegR},
			{1.00 * kegH, 0.80 * kegR},
		}
		mmrtrAddLathe(g.accent, mmrtrVec3(kegX, 0, kegZ), mmrtrVec3(0, 1, 0), kegProfile, 18, true, true)
		for _, frac := range []float64{0.14, 0.36, 0.64, 0.86} {
			hr := kegR * (0.86 + 0.15*math.Sin(frac*math.Pi))
			mmrtrAddTorus(g.steel, mmrtrVec3(kegX, frac*kegH, kegZ), mmrtrVec3(0, 1, 0), hr, 0.011*scaleR, 18, 6)
		}
		// Wooden lid rim & hemp rope coil on top.
		mmrtrAddTorus(g.trim, mmrtrVec3(kegX, kegH+0.012*sy, kegZ), mmrtrVec3(0, 1, 0), kegR*0.52, 0.014*scaleR, 16, 6)
	}
}

// mmrtrBuildPlasma builds a sci-fi matte-titanium electromagnetic plasma mortar with tripod, cooling fins, glowing cyan coils, holographic rangefinder pod, and energy canisters.
func mmrtrBuildPlasma(g *mmrtrGroups, w, d, h, elevDeg float64, ammo, lit bool, rng *mmrtrRNG) {
	defW, defD, defH := mmrtrDefaultDims("plasma")
	sx, sz, sy := w/defW, d/defD, h/defH
	scaleR := 0.5 * (sx + sz)

	elevRad := elevDeg * math.Pi / 180.0
	bDir := mmrtrNormalize(mmrtrVec3(0, math.Sin(elevRad), math.Cos(elevRad)))
	bUp := mmrtrNormalize(mmrtrVec3(0, math.Cos(elevRad), -math.Sin(elevRad)))
	bRight := mmrtrVec3(1, 0, 0)

	// 1. Armored hexagonal recoil baseplate & articulated sci-fi tripod grounded at y = 0.
	hubY := 0.44 * sy
	hubCenter := mmrtrVec3(0, hubY, -0.06*sz)

	// Grounded octagonal recoil pad directly beneath gimbal hub.
	padR := 0.34 * scaleR
	padH := 0.06 * sy
	mmrtrAddCylinder(g.steel, mmrtrVec3(0, 0, -0.06*sz), mmrtrVec3(0, padH, -0.06*sz), padR*1.06, padR*0.92, 8, true, true)
	mmrtrAddCylinder(g.barrel, mmrtrVec3(0, padH, -0.06*sz), mmrtrVec3(0, padH*1.55, -0.06*sz), padR*0.72, padR*0.58, 8, false, true)
	// Central hydraulic recoil pedestal column.
	mmrtrAddCylinder(g.steel, mmrtrVec3(0, padH*1.4, -0.06*sz), hubCenter, 0.11*scaleR, 0.13*scaleR, 12, false, true)
	mmrtrAddTorus(g.emissive, mmrtrVec3(0, padH*1.65, -0.06*sz), mmrtrVec3(0, 1, 0), 0.14*scaleR, 0.014*scaleR, 18, 6)

	// 3 heavy articulated tripod legs (two forward-splayed, one rear recoil strut).
	legAngles := []float64{0.62, math.Pi - 0.62, -math.Pi * 0.5}
	for _, ang := range legAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mmrtrVec3(ca, 0, sa)
		tang := mmrtrVec3(-sa, 0, ca)

		hip := mmrtrAdd(hubCenter, mmrtrScale(rad, 0.14*scaleR))
		knee := mmrtrAdd(mmrtrVec3(0, hubY*0.66, -0.06*sz), mmrtrScale(rad, 0.46*scaleR))
		foot := mmrtrAdd(mmrtrVec3(0, 0.045*sy, -0.06*sz), mmrtrScale(rad, 0.68*scaleR))

		// Upper armored femur strut & lower hydraulic shin.
		mmrtrAddCylinder(g.barrel, hip, knee, 0.052*scaleR, 0.042*scaleR, 10, true, true)
		mmrtrAddCylinder(g.steel, knee, foot, 0.040*scaleR, 0.032*scaleR, 10, true, true)
		// Hydraulic damper rod from pad to knee.
		damperStart := mmrtrAdd(mmrtrVec3(0, padH*1.2, -0.06*sz), mmrtrScale(rad, padR*0.75))
		mmrtrAddCylinder(g.accent, damperStart, knee, 0.018*scaleR, 0.018*scaleR, 10, true, true)
		// Armored knee joint knuckle.
		mmrtrAddSphere(g.steel, knee, 0.056*scaleR, 8, 12)
		// Wide ground-claw foot pad seated cleanly at y = 0.
		footPadC := mmrtrVec3(float64(foot.X), 0.024*sy, float64(foot.Z))
		mmrtrAddOrientedBox(g.steel, footPadC, rad, mmrtrVec3(0, 1, 0), tang, 0.11*scaleR, 0.024*sy, 0.085*scaleR)
		mmrtrAddOrientedBox(g.rubber, mmrtrAdd(footPadC, mmrtrVec3(0, 0.026*sy, 0)), rad, mmrtrVec3(0, 1, 0), tang, 0.08*scaleR, 0.012*sy, 0.065*scaleR)
		// Hazard trim strip on upper leg.
		trimC := mmrtrAdd(hip, mmrtrScale(mmrtrSub(knee, hip), 0.5))
		mmrtrAddOrientedBox(g.trim, mmrtrAdd(trimC, mmrtrVec3(0, 0.04*sy, 0)), rad, mmrtrVec3(0, 1, 0), tang, 0.06*scaleR, 0.010*sy, 0.036*scaleR)
	}

	// Gimbal elevation cradle yoke on top of hub.
	cradleY := hubY + 0.14*sy
	cradleCenter := mmrtrVec3(0, cradleY, -0.06*sz)
	mmrtrAddCylinder(g.steel, hubCenter, cradleCenter, 0.13*scaleR, 0.11*scaleR, 16, true, true)
	for _, side := range []float64{-1, 1} {
		armPos := mmrtrAdd(cradleCenter, mmrtrVec3(side*0.16*scaleR, 0.08*sy, 0))
		mmrtrAddBox(g.steel, float64(armPos.X)-0.032*scaleR, cradleY-0.03*sy, float64(armPos.Z)-0.08*scaleR,
			float64(armPos.X)+0.032*scaleR, cradleY+0.16*sy, float64(armPos.Z)+0.08*scaleR)
	}

	// 2. Matte-titanium electromagnetic accelerator barrel pitched by -elev.
	pivot := mmrtrAdd(cradleCenter, mmrtrVec3(0, 0.12*sy, 0))
	breechStart := mmrtrAdd(pivot, mmrtrScale(bDir, -0.34*sy))
	barrelLen := 1.46 * sy
	muzzlePos := mmrtrAdd(breechStart, mmrtrScale(bDir, barrelLen))
	barrelR := 0.095 * scaleR
	boreR := 0.064 * scaleR

	// Heavy armored breech capacitor housing.
	breechC := mmrtrAdd(breechStart, mmrtrScale(bDir, 0.18*sy))
	mmrtrAddOrientedBox(g.barrel, breechC, bRight, bUp, bDir, 0.145*scaleR, 0.135*scaleR, 0.20*sy)
	// Rear capacitor core glowing cap.
	mmrtrAddCylinder(g.emissive, mmrtrAdd(breechStart, mmrtrScale(bDir, -0.04*sy)), breechStart, 0.062*scaleR, 0.072*scaleR, 16, true, true)

	// Main hollow titanium accelerator tube.
	tubeStart := mmrtrAdd(breechStart, mmrtrScale(bDir, 0.34*sy))
	mmrtrAddHollowTube(g.barrel, tubeStart, muzzlePos, barrelR*1.08, barrelR, boreR, 20)

	// Twin lateral cooling fin arrays along both flanks of the barrel.
	for _, side := range []float64{-1, 1} {
		// Longitudinal rail shroud spine.
		spineC := mmrtrAdd(breechStart, mmrtrAdd(mmrtrScale(bDir, 0.62*barrelLen), mmrtrScale(bRight, side*barrelR*1.28)))
		mmrtrAddOrientedBox(g.steel, spineC, bRight, bUp, bDir, 0.024*scaleR, 0.052*scaleR, 0.34*barrelLen)

		// 7 angled brushed-titanium heatsink fins per side.
		for i := 0; i < 7; i++ {
			t := (0.34 + float64(i)*0.082) * barrelLen
			finC := mmrtrAdd(breechStart, mmrtrAdd(mmrtrScale(bDir, t), mmrtrScale(bRight, side*(barrelR*1.58))))
			mmrtrAddOrientedBox(g.accent, finC, bRight, bUp, bDir, 0.052*scaleR, 0.068*scaleR, 0.014*sy)
		}
	}

	// 5 glowing cyan electromagnetic accelerator coil rings encircling the barrel.
	for i := 0; i < 5; i++ {
		t := (0.38 + float64(i)*0.125) * barrelLen
		coilC := mmrtrAdd(breechStart, mmrtrScale(bDir, t))
		mmrtrAddTorus(g.emissive, coilC, bDir, barrelR*1.16, 0.018*scaleR, 22, 8)
		// Protective dark steel coil clamp brackets top & bottom.
		for _, uSgn := range []float64{-1, 1} {
			clC := mmrtrAdd(coilC, mmrtrScale(bUp, uSgn*barrelR*1.22))
			mmrtrAddOrientedBox(g.steel, clC, bRight, bUp, bDir, 0.032*scaleR, 0.018*scaleR, 0.026*sy)
		}
	}

	// Split-prong sci-fi muzzle stabilizer crown.
	for _, uSgn := range []float64{-1, 1} {
		prongC := mmrtrAdd(muzzlePos, mmrtrAdd(mmrtrScale(bDir, 0.06*sy), mmrtrScale(bUp, uSgn*barrelR*1.06)))
		mmrtrAddOrientedBox(g.accent, prongC, bRight, bUp, bDir, 0.056*scaleR, 0.018*scaleR, 0.095*sy)
	}
	mmrtrAddTorus(g.emissive, muzzlePos, bDir, barrelR*1.05, 0.012*scaleR, 22, 6)

	// 3. Holographic rangefinder pod mounted on left gimbal arm.
	podArmBase := mmrtrAdd(cradleCenter, mmrtrVec3(-0.18*scaleR, 0.14*sy, 0.02*sz))
	podCenter := mmrtrAdd(podArmBase, mmrtrVec3(-0.16*scaleR, 0.12*sy, 0.06*sz))
	mmrtrAddCylinder(g.steel, podArmBase, podCenter, 0.022*scaleR, 0.020*scaleR, 10, true, true)
	// Armored sensor pod housing.
	mmrtrAddOrientedBox(g.barrel, podCenter, bRight, bUp, bDir, 0.068*scaleR, 0.058*scaleR, 0.11*sy)
	mmrtrAddOrientedBox(g.trim, mmrtrAdd(podCenter, mmrtrScale(bUp, 0.062*scaleR)), bRight, bUp, bDir, 0.055*scaleR, 0.008*scaleR, 0.06*sy)
	// Rangefinder emitter lens + holographic reticle projection frame.
	lensPos := mmrtrAdd(podCenter, mmrtrScale(bDir, 0.115*sy))
	mmrtrAddCylinder(g.emissive, mmrtrAdd(podCenter, mmrtrScale(bDir, 0.09*sy)), lensPos, 0.036*scaleR, 0.032*scaleR, 14, true, true)
	if lit {
		holoCenter := mmrtrAdd(podCenter, mmrtrAdd(mmrtrScale(bUp, 0.12*sy), mmrtrScale(bDir, 0.02*sy)))
		mmrtrAddTorus(g.emissive, holoCenter, bDir, 0.062*scaleR, 0.006*scaleR, 18, 6)
		mmrtrAddOrientedBox(g.emissive, holoCenter, bRight, bUp, bDir, 0.045*scaleR, 0.004*scaleR, 0.004*scaleR)
		mmrtrAddOrientedBox(g.emissive, holoCenter, bRight, bUp, bDir, 0.004*scaleR, 0.045*scaleR, 0.004*scaleR)
	}

	// 4. Optional tactical plasma energy canister rack beside tripod.
	if ammo {
		yaw := rng.rangeFloat(-0.20, 0.20)
		cy, syaw := math.Cos(yaw), math.Sin(yaw)
		cX := mmrtrVec3(cy, 0, syaw)
		cY := mmrtrVec3(0, 1, 0)
		cZ := mmrtrVec3(-syaw, 0, cy)

		rackCenter := mmrtrVec3(0.64*sx, 0, -0.08*sz)
		rackW := 0.48 * scaleR
		rackD := 0.24 * scaleR
		rackBaseH := 0.055 * sy

		// Composite base tray + vertical end-frames.
		mmrtrAddOrientedBox(g.crate, mmrtrAdd(rackCenter, mmrtrVec3(0, rackBaseH*0.5, 0)),
			cX, cY, cZ, rackW*0.5, rackBaseH*0.5, rackD*0.5)
		for _, sgn := range []float64{-1, 1} {
			fc := mmrtrAdd(rackCenter, mmrtrAdd(mmrtrScale(cX, sgn*(rackW*0.5-0.018*scaleR)), mmrtrVec3(0, 0.17*sy, 0)))
			mmrtrAddOrientedBox(g.crate, fc, cX, cY, cZ, 0.018*scaleR, 0.17*sy, rackD*0.48)
		}

		// 3 glowing plasma energy canisters standing in the rack.
		canH := 0.40 * sy
		canR := 0.058 * scaleR
		for i := 0; i < 3; i++ {
			ox := (-0.14 + float64(i)*0.14) * scaleR
			base := mmrtrAdd(rackCenter, mmrtrAdd(mmrtrScale(cX, ox), mmrtrVec3(0, rackBaseH, 0)))
			top := mmrtrAdd(base, mmrtrVec3(0, canH, 0))
			// Bottom & top anodized caps.
			mmrtrAddCylinder(g.ammo, base, mmrtrAdd(base, mmrtrVec3(0, canH*0.22, 0)), canR, canR*1.04, 14, true, true)
			mmrtrAddCylinder(g.ammo, mmrtrAdd(base, mmrtrVec3(0, canH*0.78, 0)), top, canR*1.04, canR*0.86, 14, true, true)
			// Glowing cyan plasma containment core window.
			mmrtrAddCylinder(g.emissive, mmrtrAdd(base, mmrtrVec3(0, canH*0.22, 0)),
				mmrtrAdd(base, mmrtrVec3(0, canH*0.78, 0)), canR*0.84, canR*0.84, 14, false, false)
			// Protective cage ribs & hazard orange collar.
			mmrtrAddTorus(g.trim, mmrtrAdd(base, mmrtrVec3(0, canH*0.80, 0)), cY, canR*1.04, 0.009*scaleR, 14, 6)
			for k := 0; k < 3; k++ {
				ka := float64(k)*2.0*math.Pi/3.0 + yaw
				rc := mmrtrAdd(base, mmrtrVec3(math.Cos(ka)*canR*0.95, canH*0.5, math.Sin(ka)*canR*0.95))
				mmrtrAddCylinder(g.steel, mmrtrAdd(rc, mmrtrVec3(0, -canH*0.28, 0)),
					mmrtrAdd(rc, mmrtrVec3(0, canH*0.28, 0)), 0.008*scaleR, 0.008*scaleR, 6, true, true)
			}
		}
	}
}

func mmrtrBuildModel(opts mmrtrOptions) (*scenemodel.Built, mmrtrReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mmrtrDefaultStyle
	}
	if !mmrtrValidStyle(style) {
		return nil, mmrtrReport{}, fmt.Errorf("gen mesh mortar: invalid style %q", opts.Style)
	}
	opts.Style = style

	elev := opts.Elev
	if elev == 0 {
		elev = mmrtrDefaultElev
	}
	if elev < 40.0 || elev > 80.0 {
		return nil, mmrtrReport{}, fmt.Errorf("gen mesh mortar: elevation %v out of [40, 80]", elev)
	}

	w, d, h := mmrtrResolveDims(opts)
	rng := mmrtrNewRNG(opts.Seed)
	g := mmrtrNewGroups()

	switch style {
	case "siege":
		mmrtrBuildSiege(g, w, d, h, elev, opts.Ammo, opts.Lit, rng)
	case "plasma":
		mmrtrBuildPlasma(g, w, d, h, elev, opts.Ammo, opts.Lit, rng)
	default:
		mmrtrBuildInfantry(g, w, d, h, elev, opts.Ammo, opts.Lit, rng)
	}

	pal := mmrtrBuildPalette(style, opts.Lit)
	type mmrtrSlot struct {
		mesh *mmrtrSubmesh
		mat  scenemodel.Material
	}
	slots := []mmrtrSlot{
		{g.barrel, pal.barrel},
		{g.steel, pal.steel},
		{g.accent, pal.accent},
		{g.crate, pal.crate},
		{g.ammo, pal.ammo},
		{g.trim, pal.trim},
		{g.rubber, pal.rubber},
		{g.emissive, pal.emissive},
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, v := range sl.mesh.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		shiftY := float32(-minY)
		for _, sl := range slots {
			for i := range sl.mesh.positions {
				sl.mesh.positions[i].Y += shiftY
			}
		}
	}

	var parts []scenemodel.Part
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.WithArea(sl.mesh.positions, sl.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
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
	if totalVerts == 0 {
		return nil, mmrtrReport{}, errors.New("gen mesh mortar: generated empty mesh")
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("mortar")
	if err := root.AddChild(node); err != nil {
		return nil, mmrtrReport{}, fmt.Errorf("gen mesh mortar: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mortar": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mortar",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	cleanVec := func(v [3]float64) [3]float64 {
		for i := range v {
			if math.Abs(v[i]) < 1e-6 {
				v[i] = 0
			}
		}
		return v
	}
	bMin = cleanVec(bMin)
	bMax = cleanVec(bMax)

	rep := mmrtrReport{
		Style:     style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Elev:      elev,
		Ammo:      opts.Ammo,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Materials: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		MinY:      bMin[1],
		MaxY:      bMax[1],
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mmrtrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmortar-*.tmp")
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

func mmrtrWriteGLB(outPath string, opts mmrtrOptions) (mmrtrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmrtrReport{}, errors.New("gen mesh mortar: output path is required")
	}

	built, rep, err := mmrtrBuildModel(opts)
	if err != nil {
		return mmrtrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmrtrReport{}, fmt.Errorf("gen mesh mortar: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmrtrReport{}, fmt.Errorf("gen mesh mortar: mkdir: %w", err)
	}
	if err := mmrtrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmrtrReport{}, fmt.Errorf("gen mesh mortar: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
