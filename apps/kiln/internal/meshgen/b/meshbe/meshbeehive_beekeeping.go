package meshbe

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

const (
	mbkpgDefaultStyle  = "apiary"
	mbkpgDefaultWidth  = 1.6
	mbkpgDefaultDepth  = 0.9
	mbkpgDefaultHeight = 1.25
	mbkpgDefaultSupers = 2
	mbkpgDefaultSeed   = int64(1)
	mbkpgMinSupers     = 1
	mbkpgMaxSupers     = 5
)

// mbkpgCommand builds the apiary, skep-shelter and harvest styles of kiln gen mesh beehive, the models kiln gen mesh beekeeping made before it was merged into beehive.
var mbkpgCommand = &clikit.Command{
	Name:   "meshbeehive",
	Define: mbkpgDefine,
}

type mbkpgOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Supers int
	Open   bool
	Seed   int64
}

type mbkpgReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Supers    int        `json:"supers"`
	Open      bool       `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbkpgResult struct {
	clikit.Result
	mbkpgReport
}

func mbkpgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		supers  int
		open    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbkpgDefaultStyle, "beekeeping `style`: apiary, skep, or harvest")
	fs.Float64Var(&width, "width", mbkpgDefaultWidth, "assembly `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mbkpgDefaultDepth, "assembly `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mbkpgDefaultHeight, "reference assembly `height` in meters (> 0)")
	fs.IntVar(&supers, "supers", mbkpgDefaultSupers, "number of stacked hive super `boxes` (1..5)")
	clikit.OpenSwitchVar(fs, &open, "open", false, "open `fraction`, 0 or 1: prop hive lid open to reveal golden honeycomb frames")
	fs.Int64Var(&seed, "seed", mbkpgDefaultSeed, "deterministic PRNG `seed` for prop and color variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh beehive takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh beehive needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mbkpgValidStyle(style) {
			return clikit.Usagef("-style must be apiary, skep, or harvest, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if supers < mbkpgMinSupers || supers > mbkpgMaxSupers {
			return clikit.Usagef("-supers must be in [%d, %d], got %d", mbkpgMinSupers, mbkpgMaxSupers, supers)
		}

		opts := mbkpgOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Supers: supers,
			Open:   open,
			Seed:   seed,
		}

		rep, err := mbkpgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbkpgResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbeehive"},
			mbkpgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, supers=%d, open=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Supers, rep.Open, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbkpgValidStyle(s string) bool {
	switch s {
	case "apiary", "skep", "harvest":
		return true
	default:
		return false
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mbkpgRNG struct {
	state uint64
}

func mbkpgNewRNG(seed int64) *mbkpgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbkpgRNG{state: s}
}

func (r *mbkpgRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mbkpgRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mbkpgRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mbkpgRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// -----------------------------------------------------------------------------
// Color & Palette
// -----------------------------------------------------------------------------

type mbkpgPalette struct {
	hivePaint    [3]float64
	hivePaintAlt [3]float64
	timber       [3]float64
	metalRoof    [3]float64
	straw        [3]float64
	honeycomb    [3]float64
	smokerSteel  [3]float64
	leather      [3]float64
	glass        [3]float64
	clay         [3]float64
}

func mbkpgSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mbkpgSRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mbkpgSRGBToLinear(float64(r) / 255.0),
		mbkpgSRGBToLinear(float64(g) / 255.0),
		mbkpgSRGBToLinear(float64(b) / 255.0),
	}
}

func mbkpgBuildPalette(style string, rng *mbkpgRNG) mbkpgPalette {
	pastels := [][3]float64{
		mbkpgSRGB(238, 228, 198), // warm buttercream
		mbkpgSRGB(182, 208, 184), // sage green
		mbkpgSRGB(178, 204, 224), // sky blue
		mbkpgSRGB(236, 212, 162), // meadow ochre
	}
	idxA := rng.intn(len(pastels))
	idxB := (idxA + 1 + rng.intn(len(pastels)-1)) % len(pastels)

	pal := mbkpgPalette{
		hivePaint:    pastels[idxA],
		hivePaintAlt: pastels[idxB],
		timber:       mbkpgSRGB(148, 102, 62),
		metalRoof:    mbkpgSRGB(178, 186, 192),
		straw:        mbkpgSRGB(214, 180, 102),
		honeycomb:    mbkpgSRGB(226, 158, 34),
		smokerSteel:  mbkpgSRGB(202, 208, 214),
		leather:      mbkpgSRGB(64, 40, 28),
		glass:        mbkpgSRGB(228, 240, 244),
		clay:         mbkpgSRGB(176, 98, 66),
	}

	switch style {
	case "skep":
		pal.timber = mbkpgSRGB(118, 82, 52)
		pal.straw = mbkpgSRGB(208, 172, 92)
	case "harvest":
		pal.timber = mbkpgSRGB(162, 114, 68)
		pal.hivePaint = mbkpgSRGB(236, 224, 192)
		pal.hivePaintAlt = mbkpgSRGB(192, 212, 186)
	}
	return pal
}

// -----------------------------------------------------------------------------
// Geometry Buffers & Primitives
// -----------------------------------------------------------------------------

type mbkpgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mbkpgParts struct {
	hivePaint    *mbkpgSubmesh
	hivePaintAlt *mbkpgSubmesh
	timber       *mbkpgSubmesh
	metalRoof    *mbkpgSubmesh
	straw        *mbkpgSubmesh
	honeycomb    *mbkpgSubmesh
	smokerSteel  *mbkpgSubmesh
	leather      *mbkpgSubmesh
	glass        *mbkpgSubmesh
	clay         *mbkpgSubmesh
}

func mbkpgNewParts() *mbkpgParts {
	return &mbkpgParts{
		hivePaint:    &mbkpgSubmesh{},
		hivePaintAlt: &mbkpgSubmesh{},
		timber:       &mbkpgSubmesh{},
		metalRoof:    &mbkpgSubmesh{},
		straw:        &mbkpgSubmesh{},
		honeycomb:    &mbkpgSubmesh{},
		smokerSteel:  &mbkpgSubmesh{},
		leather:      &mbkpgSubmesh{},
		glass:        &mbkpgSubmesh{},
		clay:         &mbkpgSubmesh{},
	}
}

func (p *mbkpgParts) all() []*mbkpgSubmesh {
	return []*mbkpgSubmesh{
		p.hivePaint, p.hivePaintAlt, p.timber, p.metalRoof, p.straw,
		p.honeycomb, p.smokerSteel, p.leather, p.glass, p.clay,
	}
}

func mbkpgV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mbkpgAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mbkpgSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mbkpgScale(v math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: v.X * f, Y: v.Y * f, Z: v.Z * f}
}

func mbkpgCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mbkpgNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-9 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mbkpgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func mbkpgRotX(v math3d.Vec3, rad float64) math3d.Vec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	y := float64(v.Y)*c - float64(v.Z)*s
	z := float64(v.Y)*s + float64(v.Z)*c
	return math3d.Vec3{X: v.X, Y: float32(y), Z: float32(z)}
}

func mbkpgRotY(v math3d.Vec3, rad float64) math3d.Vec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	x := float64(v.X)*c + float64(v.Z)*s
	z := -float64(v.X)*s + float64(v.Z)*c
	return math3d.Vec3{X: float32(x), Y: v.Y, Z: float32(z)}
}

func mbkpgRotZ(v math3d.Vec3, rad float64) math3d.Vec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	x := float64(v.X)*c - float64(v.Y)*s
	y := float64(v.X)*s + float64(v.Y)*c
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: v.Z}
}

func mbkpgOrthoBasis(axis math3d.Vec3) (math3d.Vec3, math3d.Vec3, math3d.Vec3) {
	uy := mbkpgNormalize(axis)
	ref := mbkpgV3(1, 0, 0)
	if math.Abs(float64(uy.X)) > 0.9 {
		ref = mbkpgV3(0, 0, 1)
	}
	uz := mbkpgNormalize(mbkpgCross(ref, uy))
	ux := mbkpgNormalize(mbkpgCross(uy, uz))
	return ux, uy, uz
}

func (sm *mbkpgSubmesh) addVertex(pos, norm math3d.Vec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, pos)
	sm.normals = append(sm.normals, mbkpgNormalize(norm))
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mbkpgSubmesh) addTri(a, b, c math3d.Vec3) {
	n := mbkpgNormalize(mbkpgCross(mbkpgSub(b, a), mbkpgSub(c, a)))
	i0 := sm.addVertex(a, n, 0, 0)
	i1 := sm.addVertex(b, n, 1, 0)
	i2 := sm.addVertex(c, n, 0.5, 1)
	sm.indices = append(sm.indices, i0, i1, i2)
}

func (sm *mbkpgSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	n := mbkpgNormalize(mbkpgCross(mbkpgSub(b, a), mbkpgSub(c, a)))
	i0 := sm.addVertex(a, n, 0, 0)
	i1 := sm.addVertex(b, n, 1, 0)
	i2 := sm.addVertex(c, n, 1, 1)
	i3 := sm.addVertex(d, n, 0, 1)
	sm.indices = append(sm.indices, i0, i1, i2, i0, i2, i3)
}

func (sm *mbkpgSubmesh) addOrientedBox(center, ux, uy, uz math3d.Vec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(x, y, z float64) math3d.Vec3 {
		return mbkpgAdd(center, mbkpgAdd(mbkpgAdd(mbkpgScale(ux, x), mbkpgScale(uy, y)), mbkpgScale(uz, z)))
	}
	// +X
	sm.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz))
	// -X
	sm.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz))
	// +Y
	sm.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz))
	// -Y
	sm.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz))
	// +Z
	sm.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz))
	// -Z
	sm.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz))
}

func (sm *mbkpgSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	sm.addOrientedBox(mbkpgV3(cx, cy, cz), mbkpgV3(1, 0, 0), mbkpgV3(0, 1, 0), mbkpgV3(0, 0, 1), sx, sy, sz)
}

func (sm *mbkpgSubmesh) addOrientedCylinder(base, axis math3d.Vec3, rBot, rTop, length float64, segs int, capBot, capTop bool) {
	if length <= 0 || (rBot <= 0 && rTop <= 0) || segs < 3 {
		return
	}
	ux, uy, uz := mbkpgOrthoBasis(axis)
	topCenter := mbkpgAdd(base, mbkpgScale(uy, length))
	slope := (rBot - rTop) / length

	ringPos := func(center math3d.Vec3, r, ang float64) math3d.Vec3 {
		c, s := math.Cos(ang), math.Sin(ang)
		return mbkpgAdd(center, mbkpgAdd(mbkpgScale(ux, r*c), mbkpgScale(uz, r*s)))
	}
	ringNorm := func(ang float64) math3d.Vec3 {
		c, s := math.Cos(ang), math.Sin(ang)
		radial := mbkpgAdd(mbkpgScale(ux, c), mbkpgScale(uz, s))
		return mbkpgNormalize(mbkpgAdd(radial, mbkpgScale(uy, slope)))
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := u0 * 2 * math.Pi
		a1 := u1 * 2 * math.Pi

		b0 := ringPos(base, rBot, a0)
		b1 := ringPos(base, rBot, a1)
		t0 := ringPos(topCenter, rTop, a0)
		t1 := ringPos(topCenter, rTop, a1)

		n0 := ringNorm(a0)
		n1 := ringNorm(a1)

		// Outward winding for (ux, uy, uz) right-handed basis where ux x uy = uz:
		// As angle increases from ux toward uz, tangent goes from +uz toward -ux,
		// so (b0 -> t0) x (b0 -> b1) points outward.
		iB0 := sm.addVertex(b0, n0, u0, 0)
		iB1 := sm.addVertex(b1, n1, u1, 0)
		iT1 := sm.addVertex(t1, n1, u1, 1)
		iT0 := sm.addVertex(t0, n0, u0, 1)
		sm.indices = append(sm.indices, iB0, iT0, iT1, iB0, iT1, iB1)
	}

	if capBot && rBot > 0 {
		nBot := mbkpgScale(uy, -1)
		cIdx := sm.addVertex(base, nBot, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			p0 := ringPos(base, rBot, a0)
			p1 := ringPos(base, rBot, a1)
			i0 := sm.addVertex(p0, nBot, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			i1 := sm.addVertex(p1, nBot, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			sm.indices = append(sm.indices, cIdx, i0, i1)
		}
	}
	if capTop && rTop > 0 {
		nTop := uy
		cIdx := sm.addVertex(topCenter, nTop, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			p0 := ringPos(topCenter, rTop, a0)
			p1 := ringPos(topCenter, rTop, a1)
			i0 := sm.addVertex(p0, nTop, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			i1 := sm.addVertex(p1, nTop, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			sm.indices = append(sm.indices, cIdx, i1, i0)
		}
	}
}

func (sm *mbkpgSubmesh) addCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	sm.addOrientedCylinder(mbkpgV3(cx, y0, cz), mbkpgV3(0, 1, 0), rBot, rTop, h, segs, capBot, capTop)
}

func (sm *mbkpgSubmesh) addTorusRing(center, ux, uy, uz math3d.Vec3, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 0 || minorR <= 0 || majSegs < 6 || minSegs < 4 {
		return
	}
	ringPt := func(u, v float64) (math3d.Vec3, math3d.Vec3) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		radial := mbkpgAdd(mbkpgScale(ux, cu), mbkpgScale(uz, su))
		norm := mbkpgNormalize(mbkpgAdd(mbkpgScale(radial, cv), mbkpgScale(uy, sv)))
		ringCenter := mbkpgAdd(center, mbkpgScale(radial, majorR))
		pos := mbkpgAdd(ringCenter, mbkpgScale(norm, minorR))
		return pos, norm
	}

	for i := 0; i < majSegs; i++ {
		u0 := float64(i) / float64(majSegs) * 2 * math.Pi
		u1 := float64(i+1) / float64(majSegs) * 2 * math.Pi
		tu0 := float64(i) / float64(majSegs)
		tu1 := float64(i+1) / float64(majSegs)
		for j := 0; j < minSegs; j++ {
			v0 := float64(j) / float64(minSegs) * 2 * math.Pi
			v1 := float64(j+1) / float64(minSegs) * 2 * math.Pi
			tv0 := float64(j) / float64(minSegs)
			tv1 := float64(j+1) / float64(minSegs)

			p00, n00 := ringPt(u0, v0)
			p10, n10 := ringPt(u1, v0)
			p11, n11 := ringPt(u1, v1)
			p01, n01 := ringPt(u0, v1)

			i00 := sm.addVertex(p00, n00, tu0, tv0)
			i10 := sm.addVertex(p10, n10, tu1, tv0)
			i11 := sm.addVertex(p11, n11, tu1, tv1)
			i01 := sm.addVertex(p01, n01, tu0, tv1)
			sm.indices = append(sm.indices, i00, i01, i11, i00, i11, i10)
		}
	}
}

func (sm *mbkpgSubmesh) addTrapezoidTrough(cx, y0, cz, botW, topW, h, depth float64) {
	// Axis-aligned trapezoidal hive trough extending along X (width) and Z (depth).
	hbW, htW := botW*0.5, topW*0.5
	hz := depth * 0.5
	y1 := y0 + h

	pBLF := mbkpgV3(cx-hbW, y0, cz+hz)
	pBRF := mbkpgV3(cx+hbW, y0, cz+hz)
	pTRF := mbkpgV3(cx+htW, y1, cz+hz)
	pTLF := mbkpgV3(cx-htW, y1, cz+hz)

	pBLB := mbkpgV3(cx-hbW, y0, cz-hz)
	pBRB := mbkpgV3(cx+hbW, y0, cz-hz)
	pTRB := mbkpgV3(cx+htW, y1, cz-hz)
	pTLB := mbkpgV3(cx-htW, y1, cz-hz)

	// Front (+Z), Back (-Z), Left (-X), Right (+X), Bottom (-Y), Top (+Y)
	sm.addQuad(pBLF, pBRF, pTRF, pTLF)
	sm.addQuad(pBRB, pBLB, pTLB, pTRB)
	sm.addQuad(pBLB, pBLF, pTLF, pTLB)
	sm.addQuad(pBRF, pBRB, pTRB, pTRF)
	sm.addQuad(pBLB, pBRB, pBRF, pBLF)
	sm.addQuad(pTLF, pTRF, pTRB, pTLB)
}

func (p *mbkpgParts) scaleAndGround(sx, sy, sz float64) ([3]float64, [3]float64) {
	fx, fy, fz := float32(sx), float32(sy), float32(sz)
	invX, invY, invZ := float32(1.0/sx), float32(1.0/sy), float32(1.0/sz)
	minY := math.Inf(1)
	for _, sm := range p.all() {
		for i := range sm.positions {
			sm.positions[i].X *= fx
			sm.positions[i].Y *= fy
			sm.positions[i].Z *= fz
			if float64(sm.positions[i].Y) < minY {
				minY = float64(sm.positions[i].Y)
			}
		}
		for i := range sm.normals {
			n := math3d.Vec3{
				X: sm.normals[i].X * invX,
				Y: sm.normals[i].Y * invY,
				Z: sm.normals[i].Z * invZ,
			}
			sm.normals[i] = mbkpgNormalize(n)
		}
	}
	if !math.IsInf(minY, 0) && minY != 0 {
		shift := float32(-minY)
		for _, sm := range p.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}
	return p.bounds()
}

func (p *mbkpgParts) bounds() ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	found := false
	for _, sm := range p.all() {
		for _, v := range sm.positions {
			found = true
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
	if !found {
		return [3]float64{}, [3]float64{}
	}
	return mbkpgCleanVec3(bMin), mbkpgCleanVec3(bMax)
}

// -----------------------------------------------------------------------------
// Reusable Beekeeping Props & Components
// -----------------------------------------------------------------------------

func mbkpgAddHoneycombFrame(p *mbkpgParts, center, ux, uy, uz math3d.Vec3, frameW, frameH, frameT float64) {
	// Top bar with overhanging frame rest ears.
	topBarW := frameW + 0.045
	barT := 0.018
	topY := frameH*0.5 - barT*0.5
	botY := -frameH*0.5 + barT*0.5
	sideX := frameW*0.5 - barT*0.5

	pt := func(x, y, z float64) math3d.Vec3 {
		return mbkpgAdd(center, mbkpgAdd(mbkpgAdd(mbkpgScale(ux, x), mbkpgScale(uy, y)), mbkpgScale(uz, z)))
	}

	p.timber.addOrientedBox(pt(0, topY, 0), ux, uy, uz, topBarW, barT, frameT)
	p.timber.addOrientedBox(pt(0, botY, 0), ux, uy, uz, frameW, barT*0.8, frameT*0.85)
	p.timber.addOrientedBox(pt(-sideX, 0, 0), ux, uy, uz, barT, frameH-barT*1.6, frameT*0.9)
	p.timber.addOrientedBox(pt(sideX, 0, 0), ux, uy, uz, barT, frameH-barT*1.6, frameT*0.9)

	// Golden amber honeycomb wax sheet inside the frame.
	waxW := frameW - barT*2.1
	waxH := frameH - barT*2.1
	waxT := frameT * 0.62
	p.honeycomb.addOrientedBox(center, ux, uy, uz, waxW, waxH, waxT)

	// Subtle horizontal wax comb ridges on both faces for silhouette and specular breakup.
	ribs := 4
	for i := 0; i < ribs; i++ {
		ry := -waxH*0.36 + (waxH*0.72)*float64(i)/float64(ribs-1)
		p.honeycomb.addOrientedBox(pt(0, ry, waxT*0.52), ux, uy, uz, waxW*0.92, 0.009, 0.006)
		p.honeycomb.addOrientedBox(pt(0, ry, -waxT*0.52), ux, uy, uz, waxW*0.92, 0.009, 0.006)
	}
}

func mbkpgAddSmoker(p *mbkpgParts, x, y0, z, yaw float64) {
	ux := mbkpgRotY(mbkpgV3(1, 0, 0), yaw)
	uy := mbkpgV3(0, 1, 0)
	uz := mbkpgRotY(mbkpgV3(0, 0, 1), yaw)

	pt := func(lx, ly, lz float64) math3d.Vec3 {
		return mbkpgAdd(mbkpgV3(x, y0, z), mbkpgAdd(mbkpgAdd(mbkpgScale(ux, lx), mbkpgScale(uy, ly)), mbkpgScale(uz, lz)))
	}

	// Cylindrical stainless-steel fire chamber.
	bodyR := 0.052
	bodyH := 0.165
	p.smokerSteel.addOrientedCylinder(pt(0, 0, 0), uy, bodyR, bodyR, bodyH, 16, true, true)

	// Perforated heat-shield guard ring around the chamber.
	p.smokerSteel.addTorusRing(pt(0, bodyH*0.28, 0), ux, uy, uz, bodyR+0.011, 0.004, 16, 6)
	p.smokerSteel.addTorusRing(pt(0, bodyH*0.72, 0), ux, uy, uz, bodyR+0.011, 0.004, 16, 6)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		sx := math.Cos(ang) * (bodyR + 0.011)
		sz := math.Sin(ang) * (bodyR + 0.011)
		p.smokerSteel.addOrientedCylinder(pt(sx, bodyH*0.22, sz), uy, 0.003, 0.003, bodyH*0.56, 6, true, true)
	}

	// Conical smoker lid + angled spout nozzle.
	coneH := 0.075
	p.smokerSteel.addOrientedCylinder(pt(0, bodyH, 0), uy, bodyR*1.04, 0.018, coneH, 16, true, true)
	nozzleAxis := mbkpgNormalize(mbkpgAdd(mbkpgScale(uy, 0.78), mbkpgScale(uz, 0.62)))
	p.smokerSteel.addOrientedCylinder(pt(0, bodyH+coneH-0.008, 0.004), nozzleAxis, 0.016, 0.011, 0.055, 12, false, true)

	// Bellows mounted on the -Z side of the fire chamber.
	belBase := pt(0, 0.025, -bodyR-0.012)
	// Front paddle fixed to chamber.
	p.timber.addOrientedBox(mbkpgAdd(belBase, mbkpgScale(uy, 0.065)), ux, uy, uz, 0.088, 0.13, 0.012)
	// Rear angled paddle.
	tilt := -0.28
	puy := mbkpgAdd(mbkpgScale(uy, math.Cos(tilt)), mbkpgScale(uz, math.Sin(tilt)))
	puz := mbkpgAdd(mbkpgScale(uy, -math.Sin(tilt)), mbkpgScale(uz, math.Cos(tilt)))
	rearCenter := pt(0, 0.095, -bodyR-0.068)
	p.timber.addOrientedBox(rearCenter, ux, puy, puz, 0.088, 0.13, 0.012)

	// Pleated leather accordion bellows between the two paddles.
	for i := 0; i < 3; i++ {
		t := (float64(i) + 0.5) / 3.0
		lz := -bodyR - 0.020 - t*0.044
		h := 0.112 - t*0.008
		w := 0.078 - math.Mod(float64(i), 2)*0.006
		p.leather.addOrientedBox(pt(0, 0.090, lz), ux, uy, uz, w, h, 0.014)
	}
	// Air intake tube connecting bellows to bottom of fire chamber.
	p.smokerSteel.addOrientedCylinder(pt(0, 0.032, -bodyR-0.018), uz, 0.008, 0.008, 0.024, 8, true, true)
}

func mbkpgAddHoneyJar(p *mbkpgParts, x, y0, z, radius, height float64) {
	bodyH := height * 0.72
	neckH := height * 0.14
	lidH := height * 0.14

	// Outer glass jar body and tapered shoulder.
	p.glass.addCylinder(x, y0, z, radius, radius, bodyH, 14, true, false)
	p.glass.addCylinder(x, y0+bodyH, z, radius, radius*0.76, neckH, 14, false, true)

	// Golden honey fill slightly inset inside the jar.
	p.honeycomb.addCylinder(x, y0+0.006, z, radius*0.86, radius*0.86, bodyH*0.86, 12, true, true)

	// Brushed metal screw-top lid.
	p.smokerSteel.addCylinder(x, y0+bodyH+neckH-0.003, z, radius*0.82, radius*0.82, lidH, 14, true, true)
}

func mbkpgAddLangstrothHive(p *mbkpgParts, cx, y0, cz, boxW, boxD float64, supers int, open bool, primaryPaint *mbkpgSubmesh, altPaint *mbkpgSubmesh) float64 {
	// Bottom board & projecting landing board in +Z.
	baseH := 0.045
	p.timber.addBox(cx, y0+baseH*0.5, cz+0.035, boxW+0.02, baseH, boxD+0.09)
	// Dark entrance slot above the landing board.
	p.leather.addBox(cx, y0+baseH+0.012, cz+boxD*0.5+0.003, boxW*0.58, 0.020, 0.016)
	// Entrance reducer wooden cleats on left and right.
	p.timber.addBox(cx-boxW*0.38, y0+baseH+0.012, cz+boxD*0.5+0.006, boxW*0.20, 0.022, 0.020)
	p.timber.addBox(cx+boxW*0.38, y0+baseH+0.012, cz+boxD*0.5+0.006, boxW*0.20, 0.022, 0.020)

	curY := y0 + baseH

	// Deep brood box.
	broodH := 0.24
	primaryPaint.addBox(cx, curY+broodH*0.5, cz, boxW, broodH, boxD)
	// Side handhold cleats on brood box.
	p.timber.addBox(cx-boxW*0.5-0.010, curY+broodH*0.72, cz, 0.020, 0.026, boxD*0.52)
	p.timber.addBox(cx+boxW*0.5+0.010, curY+broodH*0.72, cz, 0.020, 0.026, boxD*0.52)
	p.timber.addBox(cx, curY+broodH*0.72, cz+boxD*0.5+0.010, boxW*0.52, 0.026, 0.020)
	curY += broodH

	// Stacked honey super boxes.
	superH := 0.165
	for i := 0; i < supers; i++ {
		boxMat := altPaint
		if i%2 == 1 {
			boxMat = primaryPaint
		}
		// Subtle horizontal seam recess between stacked boxes.
		p.timber.addBox(cx, curY+0.004, cz, boxW-0.012, 0.008, boxD-0.012)
		curY += 0.006

		isTopOpen := open && i == supers-1
		if isTopOpen {
			// Build four walls of the top super so the golden honeycomb frames inside are visible!
			wallT := 0.024
			pWallY := curY + superH*0.5
			boxMat.addBox(cx, pWallY, cz+boxD*0.5-wallT*0.5, boxW, superH, wallT)
			boxMat.addBox(cx, pWallY, cz-boxD*0.5+wallT*0.5, boxW, superH, wallT)
			boxMat.addBox(cx-boxW*0.5+wallT*0.5, pWallY, cz, wallT, superH, boxD-wallT*2)
			boxMat.addBox(cx+boxW*0.5-wallT*0.5, pWallY, cz, wallT, superH, boxD-wallT*2)

			// 7 internal Langstroth honeycomb frames resting across the top super.
			frameCount := 7
			innerW := boxW - wallT*2.4
			innerD := boxD - wallT*2.2
			for f := 0; f < frameCount; f++ {
				fx := cx - innerW*0.44 + (innerW*0.88)*float64(f)/float64(frameCount-1)
				// Lift one frame slightly upward for inspection readability.
				lift := 0.0
				if f == 2 {
					lift = 0.055
				}
				p.timber.addBox(fx, curY+superH-0.010+lift, cz, 0.020, 0.018, innerD+0.024)
				p.honeycomb.addBox(fx, curY+superH*0.52+lift, cz, 0.016, superH*0.76, innerD*0.92)
			}
		} else {
			boxMat.addBox(cx, curY+superH*0.5, cz, boxW, superH, boxD)
		}

		// Handhold cleats on each super.
		p.timber.addBox(cx-boxW*0.5-0.009, curY+superH*0.66, cz, 0.018, 0.022, boxD*0.46)
		p.timber.addBox(cx+boxW*0.5+0.009, curY+superH*0.66, cz, 0.018, 0.022, boxD*0.46)
		curY += superH
	}

	// Galvanized tin telescoping roof cap.
	roofW := boxW + 0.065
	roofD := boxD + 0.065
	roofH := 0.055
	if open {
		// Lid propped open toward the back (-Z) at 34 degrees on a wooden prop stick.
		tilt := -0.60
		ux := mbkpgV3(1, 0, 0)
		uy := mbkpgRotX(mbkpgV3(0, 1, 0), tilt)
		uz := mbkpgRotX(mbkpgV3(0, 0, 1), tilt)
		hinge := mbkpgV3(cx, curY+0.005, cz-boxD*0.5)
		lidCenter := mbkpgAdd(hinge, mbkpgAdd(mbkpgScale(uz, roofD*0.48), mbkpgScale(uy, roofH*0.5)))
		p.metalRoof.addOrientedBox(lidCenter, ux, uy, uz, roofW, roofH, roofD)
		// Underside wooden inner cover lip.
		p.timber.addOrientedBox(mbkpgAdd(lidCenter, mbkpgScale(uy, -roofH*0.45)), ux, uy, uz, roofW-0.04, 0.014, roofD-0.04)
		// Prop stick holding the front-right corner of the lid up.
		p.timber.addOrientedCylinder(
			mbkpgV3(cx+boxW*0.38, curY, cz+boxD*0.34),
			mbkpgV3(-0.08, 1, -0.14),
			0.009, 0.009, 0.25, 8, true, true,
		)
		return curY + 0.34
	}

	p.metalRoof.addBox(cx, curY+roofH*0.5, cz, roofW, roofH, roofD)
	// Slight crown trim on top of telescoping lid.
	p.metalRoof.addBox(cx, curY+roofH+0.006, cz, roofW-0.024, 0.012, roofD-0.024)
	return curY + roofH + 0.012
}

func mbkpgAddStrawSkep(p *mbkpgParts, cx, y0, cz, baseR, height float64, tiltedOpen bool) {
	ux := mbkpgV3(1, 0, 0)
	uy := mbkpgV3(0, 1, 0)
	uz := mbkpgV3(0, 0, 1)
	origin := mbkpgV3(cx, y0, cz)

	if tiltedOpen {
		// Wooden wedge under front edge + exposed golden honeycomb cluster inside.
		p.timber.addBox(cx, y0+0.025, cz+baseR*0.62, 0.08, 0.05, 0.04)
		p.honeycomb.addCylinder(cx, y0+0.002, cz, baseR*0.68, baseR*0.48, 0.095, 14, true, true)
		tilt := -0.44
		uy = mbkpgRotX(uy, tilt)
		uz = mbkpgRotX(uz, tilt)
		origin = mbkpgV3(cx, y0+0.035, cz-baseR*0.18)
	}

	// Stacked coiled braided straw rings tapering smoothly into a dome.
	coils := 9
	minorR := (height / float64(coils)) * 0.58
	for i := 0; i < coils; i++ {
		t := float64(i) / float64(coils-1)
		// Dome profile: wide near base, smoothly rounding at crown.
		majorR := baseR * math.Cos(t*math.Pi*0.47)
		if majorR < minorR*0.9 {
			majorR = minorR * 0.9
		}
		cy := minorR + t*(height-minorR*2.0)
		ringCenter := mbkpgAdd(origin, mbkpgScale(uy, cy))
		p.straw.addTorusRing(ringCenter, ux, uy, uz, majorR, minorR, 20, 8)
	}

	// Braided straw top knot handle.
	topCenter := mbkpgAdd(origin, mbkpgScale(uy, height-minorR*0.4))
	p.straw.addOrientedCylinder(topCenter, uy, minorR*1.1, minorR*0.55, 0.048, 10, true, true)

	// Arched bee entrance on +Z face at the base of the skep.
	entCenter := mbkpgAdd(origin, mbkpgAdd(mbkpgScale(uy, 0.042), mbkpgScale(uz, baseR+minorR*0.35)))
	p.leather.addOrientedBox(entCenter, ux, uy, uz, 0.075, 0.068, 0.032)
	// Wooden threshold lip.
	threshCenter := mbkpgAdd(origin, mbkpgAdd(mbkpgScale(uy, 0.012), mbkpgScale(uz, baseR+minorR*0.75)))
	p.timber.addOrientedBox(threshCenter, ux, uy, uz, 0.11, 0.018, 0.045)
}

func mbkpgAddClayCrock(p *mbkpgParts, cx, y0, cz, r, h float64) {
	// Turned terracotta honey crock with belly bulge and flared rim.
	p.clay.addCylinder(cx, y0, cz, r*0.76, r, h*0.45, 14, true, false)
	p.clay.addCylinder(cx, y0+h*0.45, cz, r, r*0.80, h*0.40, 14, false, false)
	p.clay.addCylinder(cx, y0+h*0.85, cz, r*0.80, r*0.92, h*0.15, 14, false, true)
	// Wax seal plug on top.
	p.honeycomb.addCylinder(cx, y0+h-0.008, cz, r*0.66, r*0.64, 0.024, 12, true, true)
	// Two small lug handles on -X and +X.
	p.clay.addBox(cx-r*0.96, y0+h*0.68, cz, 0.022, 0.036, 0.024)
	p.clay.addBox(cx+r*0.96, y0+h*0.68, cz, 0.022, 0.036, 0.024)
}

// -----------------------------------------------------------------------------
// Style Builders
// -----------------------------------------------------------------------------

func mbkpgBuildApiary(p *mbkpgParts, opts mbkpgOptions, rng *mbkpgRNG) {
	// Double-hive timber stand: four corner posts, two long rails, cross bearers, and side tool shelf.
	standW := 1.48
	standD := 0.62
	standH := 0.34
	postW := 0.068

	// Four sturdy legs.
	for _, sx := range []float64{-standW*0.5 + postW*0.5, standW*0.5 - postW*0.5} {
		for _, sz := range []float64{-standD*0.5 + postW*0.5, standD*0.5 - postW*0.5} {
			p.timber.addBox(sx, standH*0.5, sz, postW, standH, postW)
		}
	}
	// Front and rear horizontal stringers.
	railH := 0.072
	railY := standH - railH*0.5
	p.timber.addBox(0, railY, standD*0.5-0.026, standW, railH, 0.044)
	p.timber.addBox(0, railY, -standD*0.5+0.026, standW, railH, 0.044)
	// Cross bearers under the hives.
	for _, bx := range []float64{-0.64, -0.22, 0.22, 0.64} {
		p.timber.addBox(bx, railY, 0, 0.045, railH*0.85, standD-0.04)
	}
	// Lower horizontal stretcher plank connecting the legs.
	p.timber.addBox(0, 0.11, 0, standW-postW, 0.028, 0.14)

	// Side tool shelf on the +X end of the stand for smoker and honey jars.
	shelfX := standW*0.5 + 0.16
	p.timber.addBox(shelfX, standH-0.015, 0, 0.32, 0.030, standD*0.92)
	// Angled support brace under the side shelf.
	p.timber.addOrientedCylinder(
		mbkpgV3(standW*0.5-0.02, 0.12, 0),
		mbkpgV3(0.24, 0.20, 0),
		0.018, 0.018, 0.30, 8, true, true,
	)

	// Left Langstroth hive (always closed unless single-super inspection; right hive opens when -open=true).
	boxW := 0.44
	boxD := 0.52
	leftSupers := opts.Supers
	rightSupers := opts.Supers
	if opts.Supers >= 2 {
		// Subtle natural height variation between the two colonies.
		leftSupers = opts.Supers
		rightSupers = opts.Supers - (rng.intn(2))
		if rightSupers < 1 {
			rightSupers = 1
		}
	}

	mbkpgAddLangstrothHive(p, -0.34, standH, 0, boxW, boxD, leftSupers, false, p.hivePaint, p.hivePaintAlt)
	mbkpgAddLangstrothHive(p, 0.30, standH, 0, boxW, boxD, rightSupers, opts.Open, p.hivePaintAlt, p.hivePaint)

	// Extracted honeycomb frame leaning against the front-left of the timber stand.
	leanTilt := -0.34
	fux := mbkpgRotY(mbkpgV3(1, 0, 0), 0.18)
	fuy := mbkpgRotY(mbkpgRotX(mbkpgV3(0, 1, 0), leanTilt), 0.18)
	fuz := mbkpgRotY(mbkpgRotX(mbkpgV3(0, 0, 1), leanTilt), 0.18)
	mbkpgAddHoneycombFrame(p, mbkpgV3(-0.46, 0.145, standD*0.5+0.12), fux, fuy, fuz, 0.40, 0.23, 0.026)

	// Stainless-steel bee smoker with leather bellows on the side tool shelf.
	mbkpgAddSmoker(p, shelfX+0.02, standH, 0.08, -0.45+rng.rangeFloat(-0.12, 0.12))

	// Two glass jars of golden honey on the side tool shelf.
	mbkpgAddHoneyJar(p, shelfX-0.04, standH, -0.15, 0.044, 0.125)
	mbkpgAddHoneyJar(p, shelfX+0.07, standH, -0.12, 0.038, 0.105)
}

func mbkpgBuildSkep(p *mbkpgParts, opts mbkpgOptions, rng *mbkpgRNG) {
	// Medieval/cottage covered thatched-roof wooden bee-bole shelter.
	shelW := 1.48
	shelD := 0.72
	postH := 1.08
	shelfY := 0.44
	postW := 0.072

	// Four timber corner posts.
	for _, sx := range []float64{-shelW*0.5 + postW*0.5, shelW*0.5 - postW*0.5} {
		for _, sz := range []float64{-shelD*0.5 + postW*0.5, shelD*0.5 - postW*0.5} {
			p.timber.addBox(sx, postH*0.5, sz, postW, postH, postW)
		}
	}

	// Waist-height skep bench shelf (3 thick planks with subtle gaps).
	plankD := (shelD - 0.04) / 3.0
	for i := 0; i < 3; i++ {
		pz := -shelD*0.5 + 0.02 + plankD*(float64(i)+0.5)
		p.timber.addBox(0, shelfY, pz, shelW+0.04, 0.038, plankD-0.010)
	}

	// Lower crock storage rack and back weatherboarding planks.
	p.timber.addBox(0, 0.14, 0, shelW-postW, 0.030, shelD*0.62)
	for i := 0; i < 4; i++ {
		by := shelfY + 0.11 + float64(i)*0.145
		p.timber.addBox(0, by, -shelD*0.5+0.018, shelW-0.02, 0.125, 0.024)
	}

	// Top eaves beams & diagonal knee braces.
	p.timber.addBox(0, postH-0.035, shelD*0.5-0.035, shelW+0.08, 0.064, 0.056)
	p.timber.addBox(0, postH-0.035, -shelD*0.5+0.035, shelW+0.08, 0.064, 0.056)
	for _, sx := range []float64{-shelW*0.5 + postW*0.5, shelW*0.5 - postW*0.5} {
		p.timber.addBox(sx, postH-0.035, 0, 0.056, 0.064, shelD+0.04)
		dir := 1.0
		if sx > 0 {
			dir = -1.0
		}
		p.timber.addOrientedCylinder(
			mbkpgV3(sx, postH-0.24, shelD*0.5-0.035),
			mbkpgV3(dir*0.18, 0.20, 0),
			0.022, 0.022, 0.26, 8, true, true,
		)
	}

	// Pitched thatched straw roof (front & rear sloped thatch slabs + braided ridge roll).
	roofOverW := shelW + 0.28
	slopeLen := shelD*0.5 + 0.26
	slopeAng := 0.48
	ridgeY := postH + math.Sin(slopeAng)*slopeLen*0.72

	// Front roof slope (+Z)
	fux := mbkpgV3(1, 0, 0)
	fuy := mbkpgRotX(mbkpgV3(0, 1, 0), slopeAng)
	fuz := mbkpgRotX(mbkpgV3(0, 0, 1), slopeAng)
	p.straw.addOrientedBox(mbkpgV3(0, ridgeY-math.Sin(slopeAng)*slopeLen*0.44, math.Cos(slopeAng)*slopeLen*0.44), fux, fuy, fuz, roofOverW, 0.095, slopeLen)
	// Rear roof slope (-Z)
	ruy := mbkpgRotX(mbkpgV3(0, 1, 0), -slopeAng)
	ruz := mbkpgRotX(mbkpgV3(0, 0, 1), -slopeAng)
	p.straw.addOrientedBox(mbkpgV3(0, ridgeY-math.Sin(slopeAng)*slopeLen*0.44, -math.Cos(slopeAng)*slopeLen*0.44), fux, ruy, ruz, roofOverW, 0.095, slopeLen)
	// Layered eaves thatch trim and cylindrical ridge cap.
	p.straw.addOrientedCylinder(mbkpgV3(-roofOverW*0.5, ridgeY+0.02, 0), mbkpgV3(1, 0, 0), 0.058, 0.058, roofOverW, 12, true, true)
	// Timber gable end rafters.
	for _, gx := range []float64{-shelW*0.5 + 0.02, shelW*0.5 - 0.02} {
		p.timber.addBox(gx, postH+0.06, 0, 0.04, 0.14, shelD*0.55)
	}

	// Coiled woven straw skep domes arranged on the shelf.
	// Use opts.Supers to vary count between 2 and 3 skeps (clamped cleanly to shelf width).
	skepCount := 2
	if opts.Supers >= 3 {
		skepCount = 3
	}
	skepR := 0.21
	skepH := 0.38
	if skepCount == 3 {
		skepR = 0.175
		skepH = 0.34
	}
	for i := 0; i < skepCount; i++ {
		t := (float64(i) + 0.5) / float64(skepCount)
		sx := -shelW*0.46 + shelW*0.92*t
		sz := 0.03 + rng.rangeFloat(-0.02, 0.02)
		tiltThis := opts.Open && i == skepCount-1
		mbkpgAddStrawSkep(p, sx, shelfY+0.019, sz, skepR, skepH, tiltThis)
	}

	// Clay honey crocks and a small bee smoker on the lower rack.
	mbkpgAddClayCrock(p, -0.44, 0.155, 0.04, 0.088, 0.19)
	mbkpgAddClayCrock(p, -0.22, 0.155, -0.02, 0.074, 0.16)
	mbkpgAddSmoker(p, 0.38, 0.155, 0.06, -0.6)
	mbkpgAddHoneyJar(p, 0.14, 0.155, 0.04, 0.046, 0.13)
}

func mbkpgBuildHarvest(p *mbkpgParts, opts mbkpgOptions, rng *mbkpgRNG) {
	// Beekeeper's field extraction table with top-bar hive, propped open lid, smoker & row of glass honey jars.
	tableW := 1.56
	tableD := 0.78
	tableH := 0.76
	topT := 0.042
	legW := 0.062

	// Table top made of 4 timber planks.
	plankD := tableD / 4.0
	for i := 0; i < 4; i++ {
		pz := -tableD*0.5 + plankD*(float64(i)+0.5)
		p.timber.addBox(0, tableH-topT*0.5, pz, tableW, topT, plankD-0.008)
	}

	// Four legs + side aprons + lower shelf.
	legH := tableH - topT
	for _, sx := range []float64{-tableW*0.5 + 0.07, tableW*0.5 - 0.07} {
		for _, sz := range []float64{-tableD*0.5 + 0.07, tableD*0.5 - 0.07} {
			p.timber.addBox(sx, legH*0.5, sz, legW, legH, legW)
		}
	}
	p.timber.addBox(0, tableH-topT-0.045, tableD*0.5-0.07, tableW-0.14, 0.07, 0.032)
	p.timber.addBox(0, tableH-topT-0.045, -tableD*0.5+0.07, tableW-0.14, 0.07, 0.032)
	p.timber.addBox(0, 0.22, 0, tableW-0.16, 0.028, tableD-0.18)

	// Left side of table: Kenyan top-bar hive trough resting on timber end cleats.
	hiveX := -0.34
	hiveZ := -0.02
	hiveW := 0.66
	hiveD := 0.44
	hiveH := 0.26 + float64(opts.Supers-1)*0.045
	if hiveH > 0.42 {
		hiveH = 0.42
	}

	// End cleats supporting the sloped trough.
	p.timber.addBox(hiveX-hiveW*0.44, tableH+0.02, hiveZ, 0.04, 0.04, hiveD*0.92)
	p.timber.addBox(hiveX+hiveW*0.44, tableH+0.02, hiveZ, 0.04, 0.04, hiveD*0.92)

	troughY0 := tableH + 0.04
	p.hivePaint.addTrapezoidTrough(hiveX, troughY0, hiveZ, hiveW*0.76, hiveW, hiveH, hiveD)
	// Entrance holes on the front face of the top-bar hive.
	for i := -1; i <= 1; i++ {
		p.leather.addOrientedCylinder(
			mbkpgV3(hiveX+float64(i)*0.11, troughY0+0.06, hiveZ+hiveD*0.5-0.005),
			mbkpgV3(0, 0, 1),
			0.014, 0.014, 0.016, 10, true, true,
		)
	}

	// Top bars & golden wax comb bars visible along the top of the trough.
	barCount := 6 + opts.Supers
	if barCount > 11 {
		barCount = 11
	}
	topY := troughY0 + hiveH
	for i := 0; i < barCount; i++ {
		bx := hiveX - hiveW*0.42 + (hiveW*0.84)*float64(i)/float64(barCount-1)
		lift := 0.0
		if opts.Open && i == barCount/2 {
			lift = 0.075
		}
		p.timber.addBox(bx, topY+0.012+lift, hiveZ, 0.026, 0.020, hiveD+0.04)
		if opts.Open {
			p.honeycomb.addBox(bx, topY-0.022+lift, hiveZ, 0.020, 0.068, hiveD*0.82)
		}
	}

	// Galvanized metal gabled roof lid (propped open if opts.Open, closed otherwise).
	lidW := hiveW + 0.08
	lidD := hiveD + 0.08
	lidH := 0.052
	if opts.Open {
		tilt := -0.68
		ux := mbkpgV3(1, 0, 0)
		uy := mbkpgRotX(mbkpgV3(0, 1, 0), tilt)
		uz := mbkpgRotX(mbkpgV3(0, 0, 1), tilt)
		hinge := mbkpgV3(hiveX, topY+0.024, hiveZ-hiveD*0.5)
		lidCenter := mbkpgAdd(hinge, mbkpgAdd(mbkpgScale(uz, lidD*0.48), mbkpgScale(uy, lidH*0.5)))
		p.metalRoof.addOrientedBox(lidCenter, ux, uy, uz, lidW, lidH, lidD)
		// Prop stick.
		p.timber.addOrientedCylinder(
			mbkpgV3(hiveX+hiveW*0.42, topY+0.02, hiveZ+hiveD*0.26),
			mbkpgV3(-0.06, 1, -0.18),
			0.009, 0.009, 0.26, 8, true, true,
		)
	} else {
		p.metalRoof.addBox(hiveX, topY+0.022+lidH*0.5, hiveZ, lidW, lidH, lidD)
	}

	// Right side of table: stainless uncapping tray holding an extracted golden honeycomb frame.
	trayX := 0.36
	trayZ := -0.14
	p.smokerSteel.addBox(trayX, tableH+0.024, trayZ, 0.46, 0.048, 0.30)
	p.honeycomb.addBox(trayX, tableH+0.036, trayZ, 0.40, 0.018, 0.24)
	// Tilted comb frame resting on the uncapping tray.
	fux := mbkpgV3(1, 0, 0)
	fuy := mbkpgRotX(mbkpgV3(0, 1, 0), -0.52)
	fuz := mbkpgRotX(mbkpgV3(0, 0, 1), -0.52)
	mbkpgAddHoneycombFrame(p, mbkpgV3(trayX, tableH+0.125, trayZ-0.02), fux, fuy, fuz, 0.38, 0.21, 0.024)

	// Row of glass honey jars along the front-right edge of the extraction table.
	jarCount := 4
	for i := 0; i < jarCount; i++ {
		jx := 0.14 + float64(i)*0.125
		jz := 0.20 + rng.rangeFloat(-0.015, 0.015)
		jr := 0.042 + rng.rangeFloat(-0.003, 0.003)
		jh := 0.125 + rng.rangeFloat(-0.008, 0.008)
		mbkpgAddHoneyJar(p, jx, tableH, jz, jr, jh)
	}

	// Stainless-steel bee smoker on the front-center of the table.
	mbkpgAddSmoker(p, 0.02, tableH, 0.18, -0.35+rng.rangeFloat(-0.1, 0.1))

	// Extra stacked empty super box & clay crock stored on the lower shelf.
	p.hivePaintAlt.addBox(-0.36, 0.234+0.12, 0, 0.44, 0.24, 0.48)
	mbkpgAddClayCrock(p, 0.38, 0.234, 0.02, 0.095, 0.22)
}

// -----------------------------------------------------------------------------
// Scene Assembly & GLB Export
// -----------------------------------------------------------------------------

type mbkpgMatDef struct {
	name string
	sm   *mbkpgSubmesh
	mat  scenemodel.Material
}

func mbkpgBuildBeekeeping(opts mbkpgOptions) (*scenemodel.Built, mbkpgReport, error) {
	if !mbkpgValidStyle(opts.Style) {
		return nil, mbkpgReport{}, fmt.Errorf("gen mesh beehive: invalid style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width <= 0 {
		return nil, mbkpgReport{}, fmt.Errorf("gen mesh beehive: invalid width %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth <= 0 {
		return nil, mbkpgReport{}, fmt.Errorf("gen mesh beehive: invalid depth %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height <= 0 {
		return nil, mbkpgReport{}, fmt.Errorf("gen mesh beehive: invalid height %v", opts.Height)
	}
	if opts.Supers < mbkpgMinSupers || opts.Supers > mbkpgMaxSupers {
		return nil, mbkpgReport{}, fmt.Errorf("gen mesh beehive: supers must be in [%d, %d], got %d", mbkpgMinSupers, mbkpgMaxSupers, opts.Supers)
	}

	rng := mbkpgNewRNG(opts.Seed)
	pal := mbkpgBuildPalette(opts.Style, rng)
	out := mbkpgNewParts()

	switch opts.Style {
	case "apiary":
		mbkpgBuildApiary(out, opts, rng)
	case "skep":
		mbkpgBuildSkep(out, opts, rng)
	case "harvest":
		mbkpgBuildHarvest(out, opts, rng)
	}

	sx := opts.Width / mbkpgDefaultWidth
	sy := opts.Height / mbkpgDefaultHeight
	sz := opts.Depth / mbkpgDefaultDepth
	bMin, bMax := out.scaleAndGround(sx, sy, sz)

	matDefs := []mbkpgMatDef{
		{
			name: "beekeeping_hive_paint",
			sm:   out.hivePaint,
			mat: scenemodel.Material{
				Name:      "beekeeping_hive_paint",
				BaseColor: math3d.Vec4{X: float32(pal.hivePaint[0]), Y: float32(pal.hivePaint[1]), Z: float32(pal.hivePaint[2]), W: 1.0},
				Roughness: 0.62,
				Metallic:  0.02,
			},
		},
		{
			name: "beekeeping_hive_paint_alt",
			sm:   out.hivePaintAlt,
			mat: scenemodel.Material{
				Name:      "beekeeping_hive_paint_alt",
				BaseColor: math3d.Vec4{X: float32(pal.hivePaintAlt[0]), Y: float32(pal.hivePaintAlt[1]), Z: float32(pal.hivePaintAlt[2]), W: 1.0},
				Roughness: 0.62,
				Metallic:  0.02,
			},
		},
		{
			name: "beekeeping_timber",
			sm:   out.timber,
			mat: scenemodel.Material{
				Name:      "beekeeping_timber",
				BaseColor: math3d.Vec4{X: float32(pal.timber[0]), Y: float32(pal.timber[1]), Z: float32(pal.timber[2]), W: 1.0},
				Roughness: 0.78,
				Metallic:  0.02,
			},
		},
		{
			name: "beekeeping_metal_roof",
			sm:   out.metalRoof,
			mat: scenemodel.Material{
				Name:      "beekeeping_metal_roof",
				BaseColor: math3d.Vec4{X: float32(pal.metalRoof[0]), Y: float32(pal.metalRoof[1]), Z: float32(pal.metalRoof[2]), W: 1.0},
				Roughness: 0.34,
				Metallic:  0.86,
			},
		},
		{
			name: "beekeeping_straw",
			sm:   out.straw,
			mat: scenemodel.Material{
				Name:      "beekeeping_straw",
				BaseColor: math3d.Vec4{X: float32(pal.straw[0]), Y: float32(pal.straw[1]), Z: float32(pal.straw[2]), W: 1.0},
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			name: "beekeeping_honeycomb",
			sm:   out.honeycomb,
			mat: scenemodel.Material{
				Name:      "beekeeping_honeycomb",
				BaseColor: math3d.Vec4{X: float32(pal.honeycomb[0]), Y: float32(pal.honeycomb[1]), Z: float32(pal.honeycomb[2]), W: 1.0},
				Roughness: 0.36,
				Metallic:  0.04,
			},
		},
		{
			name: "beekeeping_smoker_steel",
			sm:   out.smokerSteel,
			mat: scenemodel.Material{
				Name:      "beekeeping_smoker_steel",
				BaseColor: math3d.Vec4{X: float32(pal.smokerSteel[0]), Y: float32(pal.smokerSteel[1]), Z: float32(pal.smokerSteel[2]), W: 1.0},
				Roughness: 0.24,
				Metallic:  0.92,
			},
		},
		{
			name: "beekeeping_leather",
			sm:   out.leather,
			mat: scenemodel.Material{
				Name:      "beekeeping_leather",
				BaseColor: math3d.Vec4{X: float32(pal.leather[0]), Y: float32(pal.leather[1]), Z: float32(pal.leather[2]), W: 1.0},
				Roughness: 0.72,
				Metallic:  0.03,
			},
		},
		{
			name: "beekeeping_glass",
			sm:   out.glass,
			mat: scenemodel.Material{
				Name:      "beekeeping_glass",
				BaseColor: math3d.Vec4{X: float32(pal.glass[0]), Y: float32(pal.glass[1]), Z: float32(pal.glass[2]), W: 0.42},
				Roughness: 0.10,
				Metallic:  0.05,
			},
		},
		{
			name: "beekeeping_clay",
			sm:   out.clay,
			mat: scenemodel.Material{
				Name:      "beekeeping_clay",
				BaseColor: math3d.Vec4{X: float32(pal.clay[0]), Y: float32(pal.clay[1]), Z: float32(pal.clay[2]), W: 1.0},
				Roughness: 0.76,
				Metallic:  0.02,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sm.positions,
				Normals:   md.sm.normals,
				UVs:       md.sm.uvs,
				Indices:   md.sm.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("beekeeping")
	if err := root.AddChild(node); err != nil {
		return nil, mbkpgReport{}, fmt.Errorf("gen mesh beehive: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"beekeeping": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "beekeeping",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
	}

	rep := mbkpgReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Supers:    opts.Supers,
		Open:      opts.Open,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mbkpgWriteGLB(outPath string, opts mbkpgOptions) (mbkpgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbkpgReport{}, errors.New("gen mesh beehive: output path is required")
	}
	built, rep, err := mbkpgBuildBeekeeping(opts)
	if err != nil {
		return mbkpgReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbkpgReport{}, fmt.Errorf("gen mesh beehive: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbkpgReport{}, fmt.Errorf("gen mesh beehive: mkdir: %w", err)
	}
	if err := mbkpgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbkpgReport{}, fmt.Errorf("gen mesh beehive: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mbkpgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbeehive-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
