package meshdi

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshdisplayrackCommand = &clikit.Command{
	Name:    "meshdisplayrack",
	Summary: "Generate procedural retail display rack GLBs (spinner, gondola, boutique)",
	Define:  mdsrkDefine,
}

const (
	mdsrkDefaultStyle = "spinner"
	mdsrkDefaultTiers = 4
	mdsrkDefaultSeed  = int64(1)
	mdsrkMinDim       = 0.25
	mdsrkMaxDim       = 5.0
	mdsrkMinTiers     = 2
	mdsrkMaxTiers     = 8
	mdsrkCylSegs      = 12
)

type mdsrkOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Tiers   int
	Stocked bool
	Lit     bool
	Seed    int64
}

type mdsrkReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Tiers     int        `json:"tiers"`
	Stocked   bool       `json:"stocked"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdsrkResult struct {
	clikit.Result
	mdsrkReport
}

func mdsrkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		tiers   int
		stocked bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdsrkDefaultStyle, "display rack `style`: spinner, gondola, or boutique")
	fs.Float64Var(&width, "width", 0, "rack `width` in meters (0 uses style default; otherwise 0.25..5.0)")
	fs.Float64Var(&depth, "depth", 0, "rack `depth` in meters (0 uses style default; otherwise 0.25..5.0)")
	fs.Float64Var(&height, "height", 0, "rack `height` in meters (0 uses style default; otherwise 0.25..5.0)")
	fs.IntVar(&tiers, "tiers", mdsrkDefaultTiers, "number of shelf or pocket `tiers` (2..8)")
	fs.BoolVar(&stocked, "stocked", true, "populate rack with colorful merchandise items")
	fs.BoolVar(&lit, "lit", true, "enable backlit header sign and under-shelf or spotlight illumination")
	fs.Int64Var(&seed, "seed", mdsrkDefaultSeed, "deterministic PRNG `seed` for merchandise layout and color variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh displayrack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh displayrack needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mdsrkValidStyle(styleNorm) {
			return clikit.Usagef("-style must be spinner, gondola, or boutique, got %q", style)
		}

		if err := mdsrkValidateDim("width", width); err != nil {
			return err
		}
		if err := mdsrkValidateDim("depth", depth); err != nil {
			return err
		}
		if err := mdsrkValidateDim("height", height); err != nil {
			return err
		}

		if tiers < mdsrkMinTiers || tiers > mdsrkMaxTiers {
			return clikit.Usagef("-tiers must be in [%d, %d], got %d", mdsrkMinTiers, mdsrkMaxTiers, tiers)
		}

		opts := mdsrkResolveDefaults(mdsrkOptions{
			Style:   styleNorm,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Tiers:   tiers,
			Stocked: stocked,
			Lit:     lit,
			Seed:    seed,
		})

		built, rep, err := mdsrkBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return err
		}
		rep.Output = outPath

		doc := mdsrkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshdisplayrack"},
			mdsrkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, tiers=%d, stocked=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Tiers, rep.Stocked, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mdsrkValidStyle(style string) bool {
	switch style {
	case "spinner", "gondola", "boutique":
		return true
	default:
		return false
	}
}

func mdsrkValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("-%s must be finite, got %v", name, v)
	}
	if v == 0 {
		return nil
	}
	if v < mdsrkMinDim || v > mdsrkMaxDim {
		return clikit.Usagef("-%s must be 0 or in [%v, %v], got %v", name, mdsrkMinDim, mdsrkMaxDim, v)
	}
	return nil
}

func mdsrkResolveDefaults(opts mdsrkOptions) mdsrkOptions {
	var defW, defD, defH float64
	switch opts.Style {
	case "spinner":
		defW, defD, defH = 0.58, 0.58, 1.78
	case "gondola":
		defW, defD, defH = 1.36, 0.86, 1.68
	case "boutique":
		defW, defD, defH = 1.48, 0.56, 1.88
	default:
		defW, defD, defH = 1.0, 0.6, 1.75
	}
	if opts.Width == 0 {
		opts.Width = defW
	}
	if opts.Depth == 0 {
		opts.Depth = defD
	}
	if opts.Height == 0 {
		opts.Height = defH
	}
	return opts
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Color Helpers
// ---------------------------------------------------------------------------

type mdsrkRNG struct {
	state uint64
}

func mdsrkNewRNG(seed int64) *mdsrkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mdsrkRNG{state: s}
}

func (r *mdsrkRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdsrkRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mdsrkRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func (r *mdsrkRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

func mdsrkSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mdsrkHexLinear(hexStr string) [3]float32 {
	s := strings.TrimPrefix(hexStr, "#")
	var v uint32
	for i := 0; i < len(s); i++ {
		v <<= 4
		ch := s[i]
		switch {
		case ch >= '0' && ch <= '9':
			v |= uint32(ch - '0')
		case ch >= 'a' && ch <= 'f':
			v |= uint32(ch-'a') + 10
		case ch >= 'A' && ch <= 'F':
			v |= uint32(ch-'A') + 10
		}
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(mdsrkSRGBToLinear(r)),
		float32(mdsrkSRGBToLinear(g)),
		float32(mdsrkSRGBToLinear(b)),
	}
}

// ---------------------------------------------------------------------------
// Submesh & Geometry Primitives
// ---------------------------------------------------------------------------

type mdsrkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mdsrkVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mdsrkNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mdsrkCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mdsrkSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mdsrkAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mdsrkScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mdsrkDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func (s *mdsrkSubmesh) addVertex(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, mdsrkNormalize(n))
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mdsrkSubmesh) addQuad(p0, p1, p2, p3 math3d.Vec3, n math3d.Vec3) {
	uLen := float32(math.Hypot(float64(p1.X-p0.X), math.Hypot(float64(p1.Y-p0.Y), float64(p1.Z-p0.Z))))
	vLen := float32(math.Hypot(float64(p3.X-p0.X), math.Hypot(float64(p3.Y-p0.Y), float64(p3.Z-p0.Z))))
	if uLen < 1e-6 {
		uLen = 1
	}
	if vLen < 1e-6 {
		vLen = 1
	}
	nn := mdsrkNormalize(n)
	// Ensure CCW winding matches normal direction.
	e1 := mdsrkSub(p1, p0)
	e2 := mdsrkSub(p2, p0)
	if mdsrkDot(mdsrkCross(e1, e2), nn) < 0 {
		p1, p3 = p3, p1
		uLen, vLen = vLen, uLen
	}
	i0 := s.addVertex(p0, nn, math3d.Vec2{X: 0, Y: 0})
	i1 := s.addVertex(p1, nn, math3d.Vec2{X: uLen, Y: 0})
	i2 := s.addVertex(p2, nn, math3d.Vec2{X: uLen, Y: vLen})
	i3 := s.addVertex(p3, nn, math3d.Vec2{X: 0, Y: vLen})
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mdsrkSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if (x1-x0) < 1e-6 || (y1-y0) < 1e-6 || (z1-z0) < 1e-6 {
		return
	}
	p000 := mdsrkVec3(x0, y0, z0)
	p100 := mdsrkVec3(x1, y0, z0)
	p110 := mdsrkVec3(x1, y1, z0)
	p010 := mdsrkVec3(x0, y1, z0)
	p001 := mdsrkVec3(x0, y0, z1)
	p101 := mdsrkVec3(x1, y0, z1)
	p111 := mdsrkVec3(x1, y1, z1)
	p011 := mdsrkVec3(x0, y1, z1)

	// +Z front
	s.addQuad(p001, p101, p111, p011, math3d.Vec3{X: 0, Y: 0, Z: 1})
	// -Z back
	s.addQuad(p100, p000, p010, p110, math3d.Vec3{X: 0, Y: 0, Z: -1})
	// +X right
	s.addQuad(p101, p100, p110, p111, math3d.Vec3{X: 1, Y: 0, Z: 0})
	// -X left
	s.addQuad(p000, p001, p011, p010, math3d.Vec3{X: -1, Y: 0, Z: 0})
	// +Y top
	s.addQuad(p011, p111, p110, p010, math3d.Vec3{X: 0, Y: 1, Z: 0})
	// -Y bottom
	s.addQuad(p000, p100, p101, p001, math3d.Vec3{X: 0, Y: -1, Z: 0})
}

func mdsrkRotateXYZ(v math3d.Vec3, rx, ry, rz float64) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	if rx != 0 {
		c, sn := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*sn, y*sn+z*c
	}
	if ry != 0 {
		c, sn := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*sn, -x*sn+z*c
	}
	if rz != 0 {
		c, sn := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*sn, x*sn+y*c
	}
	return mdsrkVec3(x, y, z)
}

func (s *mdsrkSubmesh) addOrientedBox(cx, cy, cz, hx, hy, hz, rx, ry, rz float64) {
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	center := mdsrkVec3(cx, cy, cz)
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		return mdsrkAdd(center, mdsrkRotateXYZ(mdsrkVec3(lx, ly, lz), rx, ry, rz))
	}
	nf := func(nx, ny, nz float64) math3d.Vec3 {
		return mdsrkNormalize(mdsrkRotateXYZ(mdsrkVec3(nx, ny, nz), rx, ry, rz))
	}

	p000 := xf(-hx, -hy, -hz)
	p100 := xf(+hx, -hy, -hz)
	p110 := xf(+hx, +hy, -hz)
	p010 := xf(-hx, +hy, -hz)
	p001 := xf(-hx, -hy, +hz)
	p101 := xf(+hx, -hy, +hz)
	p111 := xf(+hx, +hy, +hz)
	p011 := xf(-hx, +hy, +hz)

	s.addQuad(p001, p101, p111, p011, nf(0, 0, 1))
	s.addQuad(p100, p000, p010, p110, nf(0, 0, -1))
	s.addQuad(p101, p100, p110, p111, nf(1, 0, 0))
	s.addQuad(p000, p001, p011, p010, nf(-1, 0, 0))
	s.addQuad(p011, p111, p110, p010, nf(0, 1, 0))
	s.addQuad(p000, p100, p101, p001, nf(0, -1, 0))
}

func (s *mdsrkSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 6
	}
	axis := mdsrkSub(p1, p0)
	length := math.Sqrt(float64(axis.X*axis.X + axis.Y*axis.Y + axis.Z*axis.Z))
	if length < 1e-6 {
		return
	}
	dir := mdsrkScale(axis, float32(1.0/length))
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	uAxis := mdsrkNormalize(mdsrkCross(ref, dir))
	vAxis := mdsrkNormalize(mdsrkCross(dir, uAxis))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	radialWeight := float32(length / slopeLen)
	axialWeight := float32(dr / slopeLen)

	ringPos := func(center math3d.Vec3, rad, angle float64) (math3d.Vec3, math3d.Vec3) {
		ca := float32(math.Cos(angle))
		sa := float32(math.Sin(angle))
		radial := mdsrkAdd(mdsrkScale(uAxis, ca), mdsrkScale(vAxis, sa))
		pos := mdsrkAdd(center, mdsrkScale(radial, float32(rad)))
		nrm := mdsrkNormalize(mdsrkAdd(mdsrkScale(radial, radialWeight), mdsrkScale(dir, axialWeight)))
		return pos, nrm
	}

	step := 2 * math.Pi / float64(segs)
	for i := 0; i < segs; i++ {
		a0 := float64(i) * step
		a1 := float64(i+1) * step
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		b0, nb0 := ringPos(p0, r0, a0)
		b1, nb1 := ringPos(p0, r0, a1)
		t0, nt0 := ringPos(p1, r1, a0)
		t1, nt1 := ringPos(p1, r1, a1)

		i0 := s.addVertex(b0, nb0, math3d.Vec2{X: u0, Y: 0})
		i1 := s.addVertex(b1, nb1, math3d.Vec2{X: u1, Y: 0})
		i2 := s.addVertex(t1, nt1, math3d.Vec2{X: u1, Y: float32(length)})
		i3 := s.addVertex(t0, nt0, math3d.Vec2{X: u0, Y: float32(length)})
		s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
	}

	if cap0 && r0 > 1e-6 {
		nCap := mdsrkScale(dir, -1)
		cIdx := s.addVertex(p0, nCap, math3d.Vec2{X: 0.5, Y: 0.5})
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) * step
			ca := float32(math.Cos(a))
			sa := float32(math.Sin(a))
			radial := mdsrkAdd(mdsrkScale(uAxis, ca), mdsrkScale(vAxis, sa))
			pos := mdsrkAdd(p0, mdsrkScale(radial, float32(r0)))
			ring[i] = s.addVertex(pos, nCap, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			nxt := (i + 1) % segs
			s.indices = append(s.indices, cIdx, ring[nxt], ring[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		nCap := dir
		cIdx := s.addVertex(p1, nCap, math3d.Vec2{X: 0.5, Y: 0.5})
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) * step
			ca := float32(math.Cos(a))
			sa := float32(math.Sin(a))
			radial := mdsrkAdd(mdsrkScale(uAxis, ca), mdsrkScale(vAxis, sa))
			pos := mdsrkAdd(p1, mdsrkScale(radial, float32(r1)))
			ring[i] = s.addVertex(pos, nCap, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			nxt := (i + 1) % segs
			s.indices = append(s.indices, cIdx, ring[i], ring[nxt])
		}
	}
}

// ---------------------------------------------------------------------------
// Builder State
// ---------------------------------------------------------------------------

type mdsrkBuilder struct {
	steel  *mdsrkSubmesh
	chrome *mdsrkSubmesh
	brass  *mdsrkSubmesh
	wood   *mdsrkSubmesh
	sign   *mdsrkSubmesh
	glow   *mdsrkSubmesh
	red    *mdsrkSubmesh
	blue   *mdsrkSubmesh
	gold   *mdsrkSubmesh
	teal   *mdsrkSubmesh
	rng    *mdsrkRNG
}

func mdsrkNewBuilder(seed int64) *mdsrkBuilder {
	return &mdsrkBuilder{
		steel:  &mdsrkSubmesh{},
		chrome: &mdsrkSubmesh{},
		brass:  &mdsrkSubmesh{},
		wood:   &mdsrkSubmesh{},
		sign:   &mdsrkSubmesh{},
		glow:   &mdsrkSubmesh{},
		red:    &mdsrkSubmesh{},
		blue:   &mdsrkSubmesh{},
		gold:   &mdsrkSubmesh{},
		teal:   &mdsrkSubmesh{},
		rng:    mdsrkNewRNG(seed),
	}
}

func (b *mdsrkBuilder) merchColor(idx int) *mdsrkSubmesh {
	switch ((idx % 4) + 4) % 4 {
	case 0:
		return b.red
	case 1:
		return b.blue
	case 2:
		return b.gold
	default:
		return b.teal
	}
}

func (b *mdsrkBuilder) allSubmeshes() []*mdsrkSubmesh {
	return []*mdsrkSubmesh{
		b.steel, b.chrome, b.brass, b.wood, b.sign, b.glow,
		b.red, b.blue, b.gold, b.teal,
	}
}

// ---------------------------------------------------------------------------
// Style 1: Spinner (4-Sided Comic & Magazine Wire-Pocket Stand)
// ---------------------------------------------------------------------------

func mdsrkBuildSpinner(b *mdsrkBuilder, opts mdsrkOptions) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	tiers := opts.Tiers

	// Weighted pedestal base with 4 leveling feet grounded at y=0.
	baseRad := math.Min(w, d) * 0.46
	footH := 0.018
	footRad := math.Max(0.016, baseRad*0.10)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2 + math.Pi/4
		fx := math.Cos(ang) * baseRad * 0.78
		fz := math.Sin(ang) * baseRad * 0.78
		b.steel.addCylinder(mdsrkVec3(fx, 0, fz), mdsrkVec3(fx, footH, fz), footRad, footRad*0.85, 8, true, true)
	}

	// Stepped base plinth (steel outer ring + warm wood weighted top cap).
	plinthH := 0.055
	b.steel.addCylinder(mdsrkVec3(0, footH, 0), mdsrkVec3(0, footH+plinthH*0.65, 0), baseRad, baseRad*0.92, 16, true, true)
	b.wood.addCylinder(mdsrkVec3(0, footH+plinthH*0.65, 0), mdsrkVec3(0, footH+plinthH, 0), baseRad*0.88, baseRad*0.76, 16, true, true)

	// Central chrome bearing collar and main post.
	poleR := math.Max(0.014, math.Min(w, d)*0.032)
	headerH := math.Min(0.24, h*0.14)
	headerBottom := h - headerH
	carouselTop := headerBottom - 0.05
	carouselBot := footH + plinthH + 0.16
	if carouselTop <= carouselBot+0.25 {
		carouselBot = footH + plinthH + 0.06
		carouselTop = math.Max(carouselBot+0.30, headerBottom-0.02)
	}

	// Base chrome hub collar.
	b.chrome.addCylinder(mdsrkVec3(0, footH+plinthH, 0), mdsrkVec3(0, footH+plinthH+0.07, 0), poleR*2.4, poleR*1.5, mdsrkCylSegs, true, true)
	// Central vertical chrome shaft from base to header.
	b.chrome.addCylinder(mdsrkVec3(0, footH+plinthH, 0), mdsrkVec3(0, headerBottom+0.02, 0), poleR, poleR, mdsrkCylSegs, true, true)
	// Lower and upper swivel hubs.
	b.chrome.addCylinder(mdsrkVec3(0, carouselBot-0.02, 0), mdsrkVec3(0, carouselBot+0.025, 0), poleR*1.9, poleR*1.9, mdsrkCylSegs, true, true)
	b.chrome.addCylinder(mdsrkVec3(0, carouselTop-0.02, 0), mdsrkVec3(0, carouselTop+0.025, 0), poleR*1.9, poleR*1.9, mdsrkCylSegs, true, true)

	// 4-sided carousel core frame.
	coreHalfX := w * 0.24
	coreHalfZ := d * 0.24
	pocketDepth := math.Min(w, d) * 0.13
	wireR := 0.0045
	frameR := 0.008

	// 4 vertical corner frame rods.
	corners := [4][2]float64{
		{-coreHalfX, -coreHalfZ},
		{coreHalfX, -coreHalfZ},
		{coreHalfX, coreHalfZ},
		{-coreHalfX, coreHalfZ},
	}
	for _, c := range corners {
		b.steel.addCylinder(mdsrkVec3(c[0], carouselBot, c[1]), mdsrkVec3(c[0], carouselTop, c[1]), frameR, frameR, 8, true, true)
		// Spoke braces to central pole at bottom and top.
		b.steel.addCylinder(mdsrkVec3(0, carouselBot, 0), mdsrkVec3(c[0], carouselBot, c[1]), frameR*0.85, frameR*0.85, 6, true, true)
		b.steel.addCylinder(mdsrkVec3(0, carouselTop, 0), mdsrkVec3(c[0], carouselTop, c[1]), frameR*0.85, frameR*0.85, 6, true, true)
	}

	// Build wire pockets and stocked comic/magazine covers on all 4 faces across tiers.
	tierSpan := (carouselTop - carouselBot) / float64(tiers)
	for ti := 0; ti < tiers; ti++ {
		yBot := carouselBot + float64(ti)*tierSpan
		yLip := yBot + tierSpan*0.42
		yBackTop := yBot + tierSpan*0.86

		for face := 0; face < 4; face++ {
			yaw := float64(face) * math.Pi / 2
			faceHalfW := coreHalfX
			faceOut := coreHalfZ
			if face%2 == 1 {
				faceHalfW = coreHalfZ
				faceOut = coreHalfX
			}
			rotPt := func(lx, ly, lz float64) math3d.Vec3 {
				return mdsrkRotateXYZ(mdsrkVec3(lx, ly, lz), 0, yaw, 0)
			}

			// Horizontal back wire rails (bottom + upper).
			b.steel.addCylinder(rotPt(-faceHalfW, yBot, faceOut), rotPt(faceHalfW, yBot, faceOut), wireR, wireR, 6, true, true)
			b.steel.addCylinder(rotPt(-faceHalfW, yBackTop, faceOut), rotPt(faceHalfW, yBackTop, faceOut), wireR, wireR, 6, true, true)

			// Front retaining lip bar & bottom outer support bar.
			outerZ := faceOut + pocketDepth
			b.steel.addCylinder(rotPt(-faceHalfW, yBot, outerZ), rotPt(faceHalfW, yBot, outerZ), wireR, wireR, 6, true, true)
			b.steel.addCylinder(rotPt(-faceHalfW, yLip, outerZ+0.012), rotPt(faceHalfW, yLip, outerZ+0.012), wireR, wireR, 6, true, true)

			// Side pocket retaining struts (left, center divider, right).
			divPositions := []float64{-faceHalfW, 0, faceHalfW}
			for _, lx := range divPositions {
				b.steel.addCylinder(rotPt(lx, yBot, faceOut), rotPt(lx, yBot, outerZ), wireR, wireR, 6, true, true)
				b.steel.addCylinder(rotPt(lx, yBot, outerZ), rotPt(lx, yLip, outerZ+0.012), wireR, wireR, 6, true, true)
				b.steel.addCylinder(rotPt(lx, yLip, outerZ+0.012), rotPt(lx, yLip, faceOut), wireR, wireR, 6, true, true)
			}

			// Stocked comic books / magazines in the 2 pockets of this face.
			if opts.Stocked {
				for slot := 0; slot < 2; slot++ {
					slotCenterX := -faceHalfW*0.5 + float64(slot)*faceHalfW
					magW := faceHalfW * 0.78
					magH := tierSpan * b.rng.rangeF(0.72, 0.88)
					magThick := math.Min(0.016, pocketDepth*0.24)

					// Stack 2 issues per pocket (rear + front slightly offset).
					for layer := 0; layer < 2; layer++ {
						lz := faceOut + 0.014 + float64(layer)*(magThick+0.012)
						lx := slotCenterX + b.rng.rangeF(-0.008, 0.008)
						ly := yBot + 0.006 + magH*0.5
						tiltX := -0.08 - float64(layer)*0.04

						// White paper page block.
						posPage := rotPt(lx, ly, lz)
						b.sign.addOrientedBox(
							float64(posPage.X), float64(posPage.Y), float64(posPage.Z),
							magW*0.48, magH*0.49, magThick*0.42,
							tiltX, yaw, 0,
						)

						// Colorful printed front cover sheet.
						coverSub := b.merchColor(b.rng.intn(4))
						posCover := rotPt(lx, ly, lz+magThick*0.48)
						coverSub.addOrientedBox(
							float64(posCover.X), float64(posCover.Y), float64(posCover.Z),
							magW*0.49, magH*0.50, 0.003,
							tiltX, yaw, 0,
						)
					}
				}
			}
		}
	}

	// Top retail header marquee sign box.
	signW := w * 0.68
	signD := math.Min(0.09, d*0.20)
	signFrame := 0.018
	// Twin chrome risers from top hub into sign bottom.
	b.chrome.addCylinder(mdsrkVec3(-signW*0.26, carouselTop, 0), mdsrkVec3(-signW*0.26, headerBottom+0.01, 0), poleR*0.65, poleR*0.65, 8, true, true)
	b.chrome.addCylinder(mdsrkVec3(signW*0.26, carouselTop, 0), mdsrkVec3(signW*0.26, headerBottom+0.01, 0), poleR*0.65, poleR*0.65, 8, true, true)

	// Wood-trimmed marquee housing.
	b.wood.addBox(-signW*0.5, headerBottom, -signD*0.5, signW*0.5, headerBottom+signFrame, signD*0.5)
	b.wood.addBox(-signW*0.5, h-signFrame, -signD*0.5, signW*0.5, h, signD*0.5)
	b.wood.addBox(-signW*0.5, headerBottom, -signD*0.5, -signW*0.5+signFrame, h, signD*0.5)
	b.wood.addBox(signW*0.5-signFrame, headerBottom, -signD*0.5, signW*0.5, h, signD*0.5)

	// Inner backing core + front/back backlit panels.
	b.steel.addBox(-signW*0.5+signFrame, headerBottom+signFrame, -signD*0.22, signW*0.5-signFrame, h-signFrame, signD*0.22)
	b.glow.addBox(-signW*0.5+signFrame, headerBottom+signFrame, signD*0.22, signW*0.5-signFrame, h-signFrame, signD*0.48)
	b.glow.addBox(-signW*0.5+signFrame, headerBottom+signFrame, -signD*0.48, signW*0.5-signFrame, h-signFrame, -signD*0.22)
}

// ---------------------------------------------------------------------------
// Style 2: Gondola (Double-Sided Retail Pegboard & Tilted-Shelf Island Rack)
// ---------------------------------------------------------------------------

func mdsrkBuildGondola(b *mdsrkBuilder, opts mdsrkOptions) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	tiers := opts.Tiers

	halfW := w * 0.5
	halfD := d * 0.5

	// Grounded steel leveling feet + recessed kickplate at y=0.
	footH := 0.022
	kickH := 0.11
	baseDeckY := footH + kickH
	footInsetX := halfW - 0.07
	footInsetZ := halfD - 0.08
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.steel.addCylinder(
				mdsrkVec3(sx*footInsetX, 0, sz*footInsetZ),
				mdsrkVec3(sx*footInsetX, footH, sz*footInsetZ),
				0.022, 0.018, 8, true, true,
			)
		}
	}

	// Recessed kickplate plinth.
	b.steel.addBox(-halfW+0.03, footH, -halfD+0.04, halfW-0.03, baseDeckY, halfD-0.04)

	// Bottom double-sided base deck shelf with wood top inlay & front/back price strips.
	deckThick := 0.036
	b.steel.addBox(-halfW, baseDeckY, -halfD, halfW, baseDeckY+deckThick, halfD)
	b.wood.addBox(-halfW+0.015, baseDeckY+deckThick, -halfD+0.02, halfW-0.015, baseDeckY+deckThick+0.012, halfD-0.02)
	// Price-tag rails along front and back edges of base deck.
	b.sign.addBox(-halfW+0.01, baseDeckY+0.004, halfD, halfW-0.01, baseDeckY+deckThick-0.004, halfD+0.012)
	b.sign.addBox(-halfW+0.01, baseDeckY+0.004, -halfD-0.012, halfW-0.01, baseDeckY+deckThick-0.004, -halfD)

	// Header height and upright column span.
	headerH := math.Min(0.22, h*0.13)
	headerBot := h - headerH
	panelTop := headerBot - 0.06
	panelBot := baseDeckY + deckThick + 0.012
	if panelTop <= panelBot+0.30 {
		panelTop = panelBot + 0.35
		headerBot = panelTop + 0.04
	}

	// Twin end steel uprights + central spine stiffener.
	postW := 0.045
	postD := 0.065
	b.steel.addBox(-halfW+0.01, baseDeckY, -postD*0.5, -halfW+0.01+postW, panelTop+0.02, postD*0.5)
	b.steel.addBox(halfW-0.01-postW, baseDeckY, -postD*0.5, halfW-0.01, panelTop+0.02, postD*0.5)
	b.steel.addBox(-postW*0.4, baseDeckY, -postD*0.45, postW*0.4, panelTop+0.02, postD*0.45)

	// Central double-sided slatwall/pegboard core panel.
	coreHalfZ := 0.018
	b.steel.addBox(-halfW+postW+0.01, panelBot, -coreHalfZ, halfW-postW-0.01, panelTop, coreHalfZ)
	// Horizontal slatwall aluminum trim grooves on both faces.
	slatCount := 8
	for si := 1; si < slatCount; si++ {
		sy := panelBot + (panelTop-panelBot)*float64(si)/float64(slatCount)
		b.chrome.addBox(-halfW+postW+0.02, sy-0.004, coreHalfZ, halfW-postW-0.02, sy+0.004, coreHalfZ+0.005)
		b.chrome.addBox(-halfW+postW+0.02, sy-0.004, -coreHalfZ-0.005, halfW-postW-0.02, sy+0.004, -coreHalfZ)
	}

	// End-cap protective steel bumper bars.
	for _, sx := range []float64{-1, 1} {
		ex := sx * (halfW + 0.012)
		b.chrome.addCylinder(
			mdsrkVec3(ex, baseDeckY+0.02, -halfD*0.82),
			mdsrkVec3(ex, baseDeckY+0.02, halfD*0.82),
			0.009, 0.009, 8, true, true,
		)
	}

	// Distribute tiers: lower tiers are tilted wire shelves, upper tiers are hanging pegboard hooks.
	shelfTiers := tiers / 2
	if shelfTiers < 1 {
		shelfTiers = 1
	}
	tierSpan := (panelTop - panelBot - 0.08) / float64(tiers)
	innerHalfW := halfW - postW - 0.03

	for ti := 0; ti < tiers; ti++ {
		ty := panelBot + 0.14 + float64(ti)*tierSpan
		isShelf := ti < shelfTiers

		for _, side := range []float64{1, -1} {
			if isShelf {
				// Cantilevered tilted wire shelf.
				shelfD := (halfD - coreHalfZ) * (0.86 - float64(ti)*0.07)
				if shelfD < 0.16 {
					shelfD = 0.16
				}
				tilt := side * 0.09 // Slight downward tilt toward shopper.
				zc := side * (coreHalfZ + shelfD*0.5)

				// Shelf frame + wire deck slab.
				b.steel.addOrientedBox(0, ty, zc, innerHalfW, 0.011, shelfD*0.5, tilt, 0, 0)

				// Front retaining wire lip.
				lipZ := side * (coreHalfZ + shelfD - 0.006)
				lipY := ty - math.Sin(math.Abs(tilt))*(shelfD*0.5) + 0.028
				b.chrome.addCylinder(
					mdsrkVec3(-innerHalfW, lipY, lipZ),
					mdsrkVec3(innerHalfW, lipY, lipZ),
					0.0045, 0.0045, 6, true, true,
				)

				// Angled white price-tag strip along shelf front.
				priceZ := side * (coreHalfZ + shelfD + 0.006)
				priceY := ty - math.Sin(math.Abs(tilt))*(shelfD*0.5)
				b.sign.addOrientedBox(0, priceY, priceZ, innerHalfW, 0.014, 0.004, tilt, 0, 0)

				// Cantilevered side support brackets.
				for _, bx := range []float64{-innerHalfW + 0.02, innerHalfW - 0.02} {
					b.steel.addBox(bx-0.008, ty-0.07, side*coreHalfZ, bx+0.008, ty-0.005, side*(coreHalfZ+shelfD*0.65))
				}

				// Under-shelf LED strip when lit.
				if opts.Lit {
					b.glow.addBox(-innerHalfW*0.92, ty-0.018, side*(coreHalfZ+shelfD*0.18), innerHalfW*0.92, ty-0.011, side*(coreHalfZ+shelfD*0.26))
				}

				// Stocked retail boxes / gear packs on shelf.
				if opts.Stocked {
					cols := int(math.Max(3, math.Floor((innerHalfW*2)/0.18)))
					colW := (innerHalfW * 2) / float64(cols)
					for ci := 0; ci < cols; ci++ {
						if b.rng.float64() < 0.10 {
							continue // Occasional natural gap.
						}
						cx := -innerHalfW + (float64(ci)+0.5)*colW + b.rng.rangeF(-0.012, 0.012)
						boxW := colW * b.rng.rangeF(0.62, 0.80)
						boxH := math.Min(tierSpan*0.66, b.rng.rangeF(0.11, 0.21))
						boxD := shelfD * b.rng.rangeF(0.45, 0.70)
						cz := side * (coreHalfZ + shelfD*0.52)
						cy := ty + 0.012 + boxH*0.5
						merchSub := b.merchColor(b.rng.intn(4))
						merchSub.addOrientedBox(cx, cy, cz, boxW*0.5, boxH*0.5, boxD*0.5, tilt, 0, 0)
						// Front product label accent patch.
						lblZ := cz + side*(boxD*0.5+0.002)
						b.sign.addOrientedBox(cx, cy+boxH*0.08, lblZ, boxW*0.36, boxH*0.26, 0.002, tilt, 0, 0)
					}
				}
			} else {
				// Hanging pegboard display hooks.
				pegCount := int(math.Max(4, math.Floor((innerHalfW*2)/0.17)))
				pegStep := (innerHalfW * 2) / float64(pegCount)
				pegLen := math.Min(0.22, (halfD-coreHalfZ)*0.68)

				for pi := 0; pi < pegCount; pi++ {
					px := -innerHalfW + (float64(pi)+0.5)*pegStep
					pBase := mdsrkVec3(px, ty, side*coreHalfZ)
					pTip := mdsrkVec3(px, ty, side*(coreHalfZ+pegLen))
					pUp := mdsrkVec3(px, ty+0.022, side*(coreHalfZ+pegLen+0.014))

					// Mounting backplate & main peg rod + upturned tip.
					b.steel.addBox(px-0.012, ty-0.018, side*coreHalfZ, px+0.012, ty+0.018, side*(coreHalfZ+0.008))
					b.chrome.addCylinder(pBase, pTip, 0.0035, 0.0035, 6, true, true)
					b.chrome.addCylinder(pTip, pUp, 0.0035, 0.003, 6, true, true)

					// Small upper price-tag holder arm + white label plate.
					pTagEnd := mdsrkVec3(px, ty+0.032, side*(coreHalfZ+pegLen+0.018))
					b.chrome.addCylinder(mdsrkVec3(px, ty+0.032, side*coreHalfZ), pTagEnd, 0.0025, 0.0025, 6, true, true)
					b.sign.addBox(px-0.022, ty+0.018, side*(coreHalfZ+pegLen+0.016), px+0.022, ty+0.044, side*(coreHalfZ+pegLen+0.022))

					// Stocked hanging blister-pack cards along each peg.
					if opts.Stocked {
						packCount := 2 + b.rng.intn(2)
						cardW := pegStep * 0.72
						cardH := math.Min(tierSpan*0.64, 0.16)
						merchSub := b.merchColor(b.rng.intn(4))
						for ki := 0; ki < packCount; ki++ {
							kz := side * (coreHalfZ + 0.035 + float64(ki)*(pegLen-0.05)/float64(packCount))
							// Printed blister backing card.
							merchSub.addBox(px-cardW*0.5, ty-cardH+0.018, kz-0.003, px+cardW*0.5, ty+0.018, kz+0.003)
							// Raised product blister pod on front of card.
							b.sign.addBox(px-cardW*0.30, ty-cardH*0.76, kz+side*0.003, px+cardW*0.30, ty-cardH*0.18, kz+side*0.022)
						}
					}
				}
			}
		}
	}

	// Stock base deck with larger retail boxes when stocked.
	if opts.Stocked {
		cols := int(math.Max(3, math.Floor((innerHalfW*2)/0.24)))
		colW := (innerHalfW * 2) / float64(cols)
		for _, side := range []float64{1, -1} {
			for ci := 0; ci < cols; ci++ {
				cx := -innerHalfW + (float64(ci)+0.5)*colW
				boxW := colW * 0.76
				boxH := 0.11
				boxD := (halfD - coreHalfZ) * 0.62
				cz := side * (coreHalfZ + boxD*0.5 + 0.03)
				merchSub := b.merchColor(ci + b.rng.intn(2))
				merchSub.addBox(cx-boxW*0.5, panelBot, cz-boxD*0.5, cx+boxW*0.5, panelBot+boxH, cz+boxD*0.5)
			}
		}
	}

	// Illuminated overhead double-sided aisle marquee header.
	headerD := 0.11
	frameT := 0.018
	for _, rx := range []float64{-halfW + 0.12, halfW - 0.12} {
		b.chrome.addCylinder(mdsrkVec3(rx, panelTop, 0), mdsrkVec3(rx, headerBot+0.01, 0), 0.014, 0.014, mdsrkCylSegs, true, true)
	}
	b.wood.addBox(-halfW+0.02, headerBot, -headerD*0.5, halfW-0.02, headerBot+frameT, headerD*0.5)
	b.wood.addBox(-halfW+0.02, h-frameT, -headerD*0.5, halfW-0.02, h, headerD*0.5)
	b.wood.addBox(-halfW+0.02, headerBot, -headerD*0.5, -halfW+0.02+frameT, h, headerD*0.5)
	b.wood.addBox(halfW-0.02-frameT, headerBot, -headerD*0.5, halfW-0.02, h, headerD*0.5)

	b.steel.addBox(-halfW+0.02+frameT, headerBot+frameT, -headerD*0.20, halfW-0.02-frameT, h-frameT, headerD*0.20)
	b.glow.addBox(-halfW+0.02+frameT, headerBot+frameT, headerD*0.20, halfW-0.02-frameT, h-frameT, headerD*0.48)
	b.glow.addBox(-halfW+0.02+frameT, headerBot+frameT, -headerD*0.48, halfW-0.02-frameT, h-frameT, -headerD*0.20)
}

// ---------------------------------------------------------------------------
// Style 3: Boutique (Minimalist Wood-and-Brass Stepped Display & Rail Rack)
// ---------------------------------------------------------------------------

func mdsrkBuildBoutique(b *mdsrkBuilder, opts mdsrkOptions) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	tiers := opts.Tiers

	halfW := w * 0.5
	halfD := d * 0.5

	// Shadow-gap steel feet grounded at y=0.
	footH := 0.025
	plinthH := 0.085
	plinthTop := footH + plinthH
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.steel.addBox(
				sx*(halfW-0.08)-0.025, 0, sz*(halfD-0.06)-0.025,
				sx*(halfW-0.08)+0.025, footH, sz*(halfD-0.06)+0.025,
			)
		}
	}

	// Warm oak floor plinth with brushed brass perimeter inlay trim.
	b.wood.addBox(-halfW, footH, -halfD, halfW, plinthTop, halfD)
	b.brass.addBox(-halfW-0.004, plinthTop-0.014, -halfD-0.004, halfW+0.004, plinthTop-0.004, halfD+0.004)

	// Architectural brushed-brass tubular portal frame.
	tubeR := 0.014
	canopyH := 0.085
	canopyBot := h - canopyH
	postInsetX := halfW - 0.04
	postInsetZ := halfD - 0.04

	// Split layout: left 64% stepped shelves, right 36% garment hanging rail.
	divX := -halfW + w*0.64

	// Vertical brass corner & divider posts.
	postXs := []float64{-postInsetX, divX, postInsetX}
	for _, px := range postXs {
		b.brass.addCylinder(mdsrkVec3(px, plinthTop, -postInsetZ), mdsrkVec3(px, canopyBot, -postInsetZ), tubeR, tubeR, mdsrkCylSegs, true, true)
		b.brass.addCylinder(mdsrkVec3(px, plinthTop, postInsetZ), mdsrkVec3(px, canopyBot, postInsetZ), tubeR, tubeR, mdsrkCylSegs, true, true)
		// Top front-to-back tie bar.
		b.brass.addCylinder(mdsrkVec3(px, canopyBot-0.01, -postInsetZ), mdsrkVec3(px, canopyBot-0.01, postInsetZ), tubeR*0.85, tubeR*0.85, 10, true, true)
	}
	// Top horizontal brass rails (front & back).
	b.brass.addCylinder(mdsrkVec3(-postInsetX, canopyBot-0.01, -postInsetZ), mdsrkVec3(postInsetX, canopyBot-0.01, -postInsetZ), tubeR*0.9, tubeR*0.9, 10, true, true)
	b.brass.addCylinder(mdsrkVec3(-postInsetX, canopyBot-0.01, postInsetZ), mdsrkVec3(postInsetX, canopyBot-0.01, postInsetZ), tubeR*0.9, tubeR*0.9, 10, true, true)

	// Minimalist warm wood rear accent backboard behind the stepped shelf zone.
	b.wood.addBox(-postInsetX+0.01, plinthTop, -postInsetZ-0.006, divX-0.01, canopyBot, -postInsetZ+0.014)

	// Stepped wood-and-brass tiered shelves on the left zone.
	shelfMinX := -postInsetX + 0.02
	shelfMaxX := divX - 0.02
	shelfSpanY := (canopyBot - plinthTop - 0.16) / float64(tiers)
	for ti := 0; ti < tiers; ti++ {
		sy := plinthTop + 0.20 + float64(ti)*shelfSpanY
		// Subtle stepped depth recession as shelves rise.
		stepFrac := 1.0 - float64(ti)*0.07
		if stepFrac < 0.65 {
			stepFrac = 0.65
		}
		sd := (d - 0.08) * stepFrac
		zBack := -postInsetZ + 0.016
		zFront := zBack + sd
		shelfThick := 0.026

		b.wood.addBox(shelfMinX, sy, zBack, shelfMaxX, sy+shelfThick, zFront)
		// Slim brushed-brass front edge inlay.
		b.brass.addBox(shelfMinX, sy+0.004, zFront, shelfMaxX, sy+shelfThick-0.004, zFront+0.006)
		// Brass side support cleats.
		b.brass.addCylinder(mdsrkVec3(shelfMinX, sy-0.004, zBack), mdsrkVec3(shelfMinX, sy-0.004, zFront), 0.007, 0.007, 8, true, true)
		b.brass.addCylinder(mdsrkVec3(shelfMaxX, sy-0.004, zBack), mdsrkVec3(shelfMaxX, sy-0.004, zFront), 0.007, 0.007, 8, true, true)

		// Under-shelf warm LED strip when lit.
		if opts.Lit {
			b.glow.addBox(shelfMinX+0.03, sy-0.008, zBack+0.02, shelfMaxX-0.03, sy, zBack+0.042)
		}

		// Stocked boutique pedestals, shoes, handbags & collectible boxes.
		if opts.Stocked {
			slotCount := int(math.Max(2, math.Floor((shelfMaxX-shelfMinX)/0.24)))
			slotW := (shelfMaxX - shelfMinX) / float64(slotCount)
			for si := 0; si < slotCount; si++ {
				cx := shelfMinX + (float64(si)+0.5)*slotW
				cz := (zBack + zFront) * 0.5
				topY := sy + shelfThick

				// Small display riser block on alternating slots.
				if (ti+si)%2 == 0 {
					riserH := 0.032
					b.sign.addBox(cx-slotW*0.34, topY, cz-sd*0.28, cx+slotW*0.34, topY+riserH, cz+sd*0.28)
					topY += riserH
				}

				merchSub := b.merchColor(b.rng.intn(4))
				kind := (ti + si + int(opts.Seed)) % 3
				if kind < 0 {
					kind = -kind
				}
				switch kind {
				case 0:
					// Stylized designer sneaker / shoe silhouette.
					shoeL := math.Min(0.22, sd*0.66)
					shoeW := math.Min(0.085, slotW*0.36)
					yaw := b.rng.rangeF(-0.35, 0.35)
					// Crisp white rubber sole.
					b.sign.addOrientedBox(cx, topY+0.012, cz, shoeW*0.5, 0.012, shoeL*0.5, 0, yaw, 0)
					// Shoe upper & heel counter.
					merchSub.addOrientedBox(cx, topY+0.038, cz-shoeL*0.08, shoeW*0.46, 0.022, shoeL*0.38, 0, yaw, 0)
					merchSub.addOrientedBox(cx, topY+0.062, cz-shoeL*0.22, shoeW*0.42, 0.022, shoeL*0.18, 0, yaw, 0)
				case 1:
					// Structured boutique handbag with brass handle.
					bagW := math.Min(0.16, slotW*0.60)
					bagH := math.Min(0.13, shelfSpanY*0.46)
					bagD := math.Min(0.07, sd*0.32)
					merchSub.addBox(cx-bagW*0.5, topY, cz-bagD*0.5, cx+bagW*0.5, topY+bagH, cz+bagD*0.5)
					// Brass clasp & top handle arch.
					b.brass.addBox(cx-0.014, topY+bagH*0.58, cz+bagD*0.5, cx+0.014, topY+bagH*0.72, cz+bagD*0.5+0.008)
					b.brass.addCylinder(mdsrkVec3(cx-bagW*0.26, topY+bagH, cz), mdsrkVec3(cx-bagW*0.26, topY+bagH+0.035, cz), 0.004, 0.004, 6, true, true)
					b.brass.addCylinder(mdsrkVec3(cx+bagW*0.26, topY+bagH, cz), mdsrkVec3(cx+bagW*0.26, topY+bagH+0.035, cz), 0.004, 0.004, 6, true, true)
					b.brass.addCylinder(mdsrkVec3(cx-bagW*0.26, topY+bagH+0.035, cz), mdsrkVec3(cx+bagW*0.26, topY+bagH+0.035, cz), 0.004, 0.004, 6, true, true)
				default:
					// Folded apparel stack (2 layers).
					foldW := math.Min(0.18, slotW*0.66)
					foldD := math.Min(0.18, sd*0.60)
					merchSub.addBox(cx-foldW*0.5, topY, cz-foldD*0.5, cx+foldW*0.5, topY+0.036, cz+foldD*0.5)
					b.merchColor(b.rng.intn(4)).addBox(cx-foldW*0.46, topY+0.036, cz-foldD*0.46, cx+foldW*0.46, topY+0.068, cz+foldD*0.46)
				}
			}
		}
	}

	// Side clothing rail bar on the right zone.
	railY := canopyBot - 0.16
	railMinX := divX + 0.015
	railMaxX := postInsetX - 0.015
	b.chrome.addCylinder(mdsrkVec3(railMinX, railY, 0), mdsrkVec3(railMaxX, railY, 0), 0.012, 0.012, mdsrkCylSegs, true, true)
	// Vertical suspension drops from top frame to rail ends.
	b.brass.addCylinder(mdsrkVec3(railMinX+0.02, railY, 0), mdsrkVec3(railMinX+0.02, canopyBot, 0), 0.007, 0.007, 8, true, true)
	b.brass.addCylinder(mdsrkVec3(railMaxX-0.02, railY, 0), mdsrkVec3(railMaxX-0.02, canopyBot, 0), 0.007, 0.007, 8, true, true)

	// Stocked draped garments on chrome hangers.
	if opts.Stocked && (railMaxX-railMinX) > 0.16 {
		hangCount := int(math.Max(3, math.Min(6, math.Floor((railMaxX-railMinX)/0.095))))
		hangSpan := railMaxX - railMinX - 0.08
		for hi := 0; hi < hangCount; hi++ {
			hx := railMinX + 0.04 + hangSpan*(float64(hi)+0.5)/float64(hangCount)
			garmentH := math.Min(railY-plinthTop-0.24, b.rng.rangeF(0.62, 0.84))
			if garmentH < 0.25 {
				garmentH = 0.25
			}
			garmentD := math.Min(0.36, d*0.66)
			// Chrome hanger hook + angled shoulder bar.
			b.chrome.addCylinder(mdsrkVec3(hx, railY+0.018, 0), mdsrkVec3(hx, railY-0.045, 0), 0.003, 0.003, 6, true, true)
			b.chrome.addCylinder(mdsrkVec3(hx, railY-0.045, 0), mdsrkVec3(hx, railY-0.095, -garmentD*0.44), 0.004, 0.004, 6, true, true)
			b.chrome.addCylinder(mdsrkVec3(hx, railY-0.045, 0), mdsrkVec3(hx, railY-0.095, garmentD*0.44), 0.004, 0.004, 6, true, true)

			// Stylized draped garment body.
			merchSub := b.merchColor(hi + b.rng.intn(3))
			gTop := railY - 0.085
			merchSub.addBox(hx-0.018, gTop-garmentH, -garmentD*0.46, hx+0.018, gTop, garmentD*0.46)
		}
		// Display box on the plinth below the garment rail.
		b.sign.addBox(railMinX+0.05, plinthTop, -halfD*0.45, railMaxX-0.05, plinthTop+0.11, halfD*0.45)
	}

	// Top oak header canopy & track spotlights.
	b.wood.addBox(-halfW, canopyBot, -halfD, halfW, h, halfD)
	b.brass.addBox(-halfW-0.003, canopyBot, halfD-0.006, halfW+0.003, canopyBot+0.014, halfD+0.004)
	// Front brand nameplate strip.
	b.sign.addBox(-w*0.26, canopyBot+0.02, halfD, w*0.26, h-0.018, halfD+0.008)

	// 3 angled brass track-spotlight cans under the front edge of canopy.
	spotXs := []float64{-w * 0.32, 0, w * 0.32}
	for _, sx := range spotXs {
		pTop := mdsrkVec3(sx, canopyBot, halfD-0.08)
		pLens := mdsrkVec3(sx, canopyBot-0.075, halfD-0.12)
		b.brass.addCylinder(pTop, pLens, 0.024, 0.028, mdsrkCylSegs, true, true)
		pGlow := mdsrkVec3(sx, canopyBot-0.080, halfD-0.123)
		b.glow.addCylinder(pLens, pGlow, 0.023, 0.023, mdsrkCylSegs, true, true)
	}
}

// ---------------------------------------------------------------------------
// Scene Assembly, Grounding & GLB Material Mapping
// ---------------------------------------------------------------------------

func mdsrkBuild(opts mdsrkOptions) (*scenemodel.Built, mdsrkReport, error) {
	b := mdsrkNewBuilder(opts.Seed)

	switch opts.Style {
	case "spinner":
		mdsrkBuildSpinner(b, opts)
	case "gondola":
		mdsrkBuildGondola(b, opts)
	case "boutique":
		mdsrkBuildBoutique(b, opts)
	default:
		return nil, mdsrkReport{}, fmt.Errorf("gen mesh displayrack: unsupported style %q", opts.Style)
	}

	// Ground mesh so minY == 0 and compute final bounds.
	minY := math.Inf(1)
	for _, sm := range b.allSubmeshes() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mdsrkReport{}, fmt.Errorf("gen mesh displayrack: generated empty geometry")
	}
	shiftY := float32(-minY)
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sm := range b.allSubmeshes() {
		for i := range sm.positions {
			sm.positions[i].Y += shiftY
			p := sm.positions[i]
			if float64(p.X) < bMin[0] {
				bMin[0] = float64(p.X)
			}
			if float64(p.Y) < bMin[1] {
				bMin[1] = float64(p.Y)
			}
			if float64(p.Z) < bMin[2] {
				bMin[2] = float64(p.Z)
			}
			if float64(p.X) > bMax[0] {
				bMax[0] = float64(p.X)
			}
			if float64(p.Y) > bMax[1] {
				bMax[1] = float64(p.Y)
			}
			if float64(p.Z) > bMax[2] {
				bMax[2] = float64(p.Z)
			}
		}
	}

	steelLin := mdsrkHexLinear("#2D333B")
	chromeLin := mdsrkHexLinear("#DDE3EA")
	brassLin := mdsrkHexLinear("#D4A84E")
	woodLin := mdsrkHexLinear("#8A5A36")
	signLin := mdsrkHexLinear("#F2F4F7")
	redLin := mdsrkHexLinear("#D63B36")
	blueLin := mdsrkHexLinear("#2B6FD6")
	goldLin := mdsrkHexLinear("#E5A928")
	tealLin := mdsrkHexLinear("#2A9D8F")

	var glowBase math3d.Vec4
	var glowEmissive math3d.Vec3
	glowRough := float32(0.18)
	if opts.Lit {
		gl := mdsrkHexLinear("#FFF4D2")
		glowBase = math3d.Vec4{X: gl[0], Y: gl[1], Z: gl[2], W: 1}
		glowEmissive = math3d.Vec3{X: gl[0] * 2.2, Y: gl[1] * 2.2, Z: gl[2] * 2.2}
	} else {
		gl := mdsrkHexLinear("#D6DCE2")
		glowBase = math3d.Vec4{X: gl[0], Y: gl[1], Z: gl[2], W: 1}
		glowEmissive = math3d.Vec3{}
		glowRough = 0.42
	}

	type mdsrkSlot struct {
		name string
		sm   *mdsrkSubmesh
		mat  scenemodel.Material
	}
	slots := []mdsrkSlot{
		{
			name: "displayrack_steel",
			sm:   b.steel,
			mat: scenemodel.Material{
				Name:      "displayrack_steel",
				BaseColor: math3d.Vec4{X: steelLin[0], Y: steelLin[1], Z: steelLin[2], W: 1},
				Metallic:  0.62,
				Roughness: 0.38,
				IOR:       1.5,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "displayrack_chrome",
			sm:   b.chrome,
			mat: scenemodel.Material{
				Name:      "displayrack_chrome",
				BaseColor: math3d.Vec4{X: chromeLin[0], Y: chromeLin[1], Z: chromeLin[2], W: 1},
				Metallic:  0.95,
				Roughness: 0.14,
				IOR:       1.5,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "displayrack_brass",
			sm:   b.brass,
			mat: scenemodel.Material{
				Name:      "displayrack_brass",
				BaseColor: math3d.Vec4{X: brassLin[0], Y: brassLin[1], Z: brassLin[2], W: 1},
				Metallic:  0.90,
				Roughness: 0.24,
				IOR:       1.5,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "displayrack_wood",
			sm:   b.wood,
			mat: scenemodel.Material{
				Name:      "displayrack_wood",
				BaseColor: math3d.Vec4{X: woodLin[0], Y: woodLin[1], Z: woodLin[2], W: 1},
				Metallic:  0.0,
				Roughness: 0.52,
				IOR:       1.5,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "displayrack_sign",
			sm:   b.sign,
			mat: scenemodel.Material{
				Name:      "displayrack_sign",
				BaseColor: math3d.Vec4{X: signLin[0], Y: signLin[1], Z: signLin[2], W: 1},
				Metallic:  0.02,
				Roughness: 0.35,
				IOR:       1.5,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "displayrack_glow",
			sm:   b.glow,
			mat: scenemodel.Material{
				Name:      "displayrack_glow",
				BaseColor: glowBase,
				Metallic:  0.0,
				Roughness: glowRough,
				Emissive:  glowEmissive,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "displayrack_cover_red",
			sm:   b.red,
			mat: scenemodel.Material{
				Name:      "displayrack_cover_red",
				BaseColor: math3d.Vec4{X: redLin[0], Y: redLin[1], Z: redLin[2], W: 1},
				Metallic:  0.04,
				Roughness: 0.32,
				IOR:       1.5,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "displayrack_cover_blue",
			sm:   b.blue,
			mat: scenemodel.Material{
				Name:      "displayrack_cover_blue",
				BaseColor: math3d.Vec4{X: blueLin[0], Y: blueLin[1], Z: blueLin[2], W: 1},
				Metallic:  0.04,
				Roughness: 0.32,
				IOR:       1.5,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "displayrack_cover_gold",
			sm:   b.gold,
			mat: scenemodel.Material{
				Name:      "displayrack_cover_gold",
				BaseColor: math3d.Vec4{X: goldLin[0], Y: goldLin[1], Z: goldLin[2], W: 1},
				Metallic:  0.06,
				Roughness: 0.34,
				IOR:       1.5,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "displayrack_cover_teal",
			sm:   b.teal,
			mat: scenemodel.Material{
				Name:      "displayrack_cover_teal",
				BaseColor: math3d.Vec4{X: tealLin[0], Y: tealLin[1], Z: tealLin[2], W: 1},
				Metallic:  0.04,
				Roughness: 0.36,
				IOR:       1.5,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make(map[uint32]string, len(slots))
	matList := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.sm.indices) == 0 {
			continue
		}
		totalTris += len(sl.sm.indices) / 3
		matNames[nextID] = sl.name
		matList = append(matList, sl.name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sm.positions,
				Normals:   sl.sm.normals,
				UVs:       sl.sm.uvs,
				Indices:   sl.sm.indices,
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		nextID++
	}

	nodeName := "displayrack_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mdsrkReport{}, fmt.Errorf("gen mesh displayrack: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	scenelod.NameMaterials(built, matNames)

	rep := mdsrkReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Tiers:     opts.Tiers,
		Stocked:   opts.Stocked,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matList,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}
